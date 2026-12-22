// Package config 解析本地配置。只有 HTTP 入口才按需读取凭据。
package config

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// Config 只存凭据来源，可以安全展示。
type Config struct {
	Mode    string `toml:"mode" json:"mode"`
	Storage struct {
		Path string `toml:"path" json:"path"`
	} `toml:"storage" json:"storage"`
	Server struct {
		Listen string `toml:"listen" json:"listen"`
		Cert   string `toml:"tls_cert_file" json:"tls_cert_file,omitempty"`
		Key    string `toml:"tls_key_file" json:"tls_key_file,omitempty"`
	} `toml:"server" json:"server"`
	Remote struct {
		URL string `toml:"url" json:"url,omitempty"`
	} `toml:"remote" json:"remote"`
	Auth struct {
		Env  string `toml:"token_env" json:"token_env,omitempty"`
		File string `toml:"token_file" json:"token_file,omitempty"`
	} `toml:"auth" json:"auth"`
}

func expand(path, home string) string {
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(home, path[2:])
	}
	return path
}

// Path 按命令行、环境变量和 XDG 默认目录的优先级定位配置。
func Path(custom string) (string, error) {
	if custom != "" {
		return custom, nil
	}
	if p := os.Getenv("LEARNINGWIKI_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "learningwiki", "config.toml"), nil
}

// Load 只在默认配置缺失时使用内置值，不创建配置或数据库。
func Load(custom string) (Config, error) {
	var c Config
	path, err := Path(custom)
	if err != nil {
		return c, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return c, err
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	c.Mode = "local"
	c.Storage.Path = filepath.Join(data, "learningwiki", "learningwiki.db")
	c.Server.Listen = "127.0.0.1:8765"
	meta, err := toml.DecodeFile(path, &c)
	if err != nil && (!errors.Is(err, os.ErrNotExist) || custom != "" || os.Getenv("LEARNINGWIKI_CONFIG") != "") {
		return c, err
	}
	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return c, fmt.Errorf("未知配置项 %s", unknown[0])
	}
	for _, p := range []*string{&c.Auth.File, &c.Storage.Path, &c.Server.Cert, &c.Server.Key} {
		*p = expand(*p, home)
	}
	if c.Auth.File != "" && c.Auth.Env != "" {
		return c, errors.New("token_env 和 token_file 只能配置一个")
	}
	if c.Auth.File == "" && c.Auth.Env == "" {
		c.Auth.Env = "LEARNINGWIKI_TOKEN"
	}
	switch c.Mode {
	case "local":
		if c.Storage.Path == "" {
			return c, errors.New("storage.path 不能为空")
		}
	case "remote":
		u, err := url.Parse(c.Remote.URL)
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !(u.Scheme == "https" || u.Scheme == "http" && loopback(u.Hostname())) {
			return c, errors.New("remote.url 必须是无凭据和查询参数的 HTTPS 地址，仅回环可使用 HTTP")
		}
	default:
		return c, errors.New("mode 必须为 local 或 remote")
	}
	return c, nil
}

func loopback(host string) bool { return host == "localhost" || net.ParseIP(host).IsLoopback() }

// CheckListener 拒绝把明文 MCP 暴露到非回环地址。
func (c Config) CheckListener() error {
	host, _, err := net.SplitHostPort(c.Server.Listen)
	if err != nil {
		return err
	}
	if (c.Server.Cert == "") != (c.Server.Key == "") {
		return errors.New("TLS 证书和私钥需同时配置")
	}
	if !loopback(host) && c.Server.Cert == "" {
		return errors.New("非回环监听必须配置 TLS")
	}
	return nil
}

// Token 按需读取非空凭据，拒绝其他用户可访问的文件。
func (c Config) Token() (string, error) {
	value := os.Getenv(c.Auth.Env)
	if c.Auth.File != "" {
		f, err := os.Open(c.Auth.File)
		if err != nil {
			return "", err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return "", errors.New("凭据需使用仅本人可读的普通文件")
		}
		b, err := io.ReadAll(f)
		if err != nil {
			return "", err
		}
		value = strings.TrimSpace(string(b))
	}
	if value == "" || strings.ContainsAny(value, " \t\r\n") {
		return "", errors.New("缺少有效的 Learning Wiki Token")
	}
	return value, nil
}

// Generate 生成独立的随机凭据，不修改现有配置。
func Generate() string {
	var buf [32]byte
	rand.Read(buf[:])
	return "lw_" + base64.RawURLEncoding.EncodeToString(buf[:])
}
