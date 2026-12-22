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
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"
)

// OAuthConfig 配置 MCP OAuth 2.1 资源服务器（RS）的验签与单人白名单。
type OAuthConfig struct {
	Enabled         bool     `toml:"enabled" json:"enabled,omitempty"`
	Issuer          string   `toml:"issuer" json:"issuer,omitempty"`
	JWKSURL         string   `toml:"jwks_url" json:"jwks_url,omitempty"`
	AllowedSubjects []string `toml:"allowed_subjects" json:"allowed_subjects,omitempty"`
	RequiredScopes  []string `toml:"required_scopes" json:"required_scopes,omitempty"`
}

// Config 只存凭据来源，可以安全展示。
type Config struct {
	Mode    string `toml:"mode" json:"mode"`
	Storage struct {
		Path string `toml:"path" json:"path"`
	} `toml:"storage" json:"storage"`
	Server struct {
		Listen    string `toml:"listen" json:"listen"`
		PublicURL string `toml:"public_url" json:"public_url,omitempty"`
		Cert      string `toml:"tls_cert_file" json:"tls_cert_file,omitempty"`
		Key       string `toml:"tls_key_file" json:"tls_key_file,omitempty"`
	} `toml:"server" json:"server"`
	Remote struct {
		URL string `toml:"url" json:"url,omitempty"`
	} `toml:"remote" json:"remote"`
	Auth struct {
		Env   string      `toml:"token_env" json:"token_env,omitempty"`
		File  string      `toml:"token_file" json:"token_file,omitempty"`
		OAuth OAuthConfig `toml:"oauth" json:"oauth,omitzero"`
	} `toml:"auth" json:"auth"`

	staticTokenExplicit bool
}

// Load 只在默认配置缺失时使用内置值，不创建配置或数据库。
func Load(custom string) (Config, error) {
	var c Config
	path, err := Path(custom)
	if err != nil {
		return c, err
	}
	c.Mode = "local"
	c.Server.Listen = "127.0.0.1:8765"
	meta, err := toml.DecodeFile(path, &c)
	if err != nil && (!errors.Is(err, os.ErrNotExist) || custom != "" || os.Getenv("LEARNINGWIKI_CONFIG") != "") {
		return c, err
	}
	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return c, fmt.Errorf("未知配置项 %s", unknown[0])
	}
	for _, p := range []*string{&c.Auth.File, &c.Storage.Path, &c.Server.Cert, &c.Server.Key} {
		*p, err = expand(*p)
		if err != nil {
			return c, err
		}
	}
	if c.Auth.File != "" && c.Auth.Env != "" {
		return c, errors.New("token_env 和 token_file 只能配置一个")
	}
	c.staticTokenExplicit = meta.IsDefined("auth", "token_env") || meta.IsDefined("auth", "token_file")
	if c.Auth.File == "" && c.Auth.Env == "" {
		c.Auth.Env = "LEARNINGWIKI_TOKEN"
	}
	c.Server.PublicURL = strings.TrimSpace(c.Server.PublicURL)
	c.Auth.OAuth.Issuer = strings.TrimSpace(c.Auth.OAuth.Issuer)
	c.Auth.OAuth.JWKSURL = strings.TrimSpace(c.Auth.OAuth.JWKSURL)
	for i := range c.Auth.OAuth.AllowedSubjects {
		c.Auth.OAuth.AllowedSubjects[i] = strings.TrimSpace(c.Auth.OAuth.AllowedSubjects[i])
	}
	for i := range c.Auth.OAuth.RequiredScopes {
		c.Auth.OAuth.RequiredScopes[i] = strings.TrimSpace(c.Auth.OAuth.RequiredScopes[i])
	}
	switch c.Mode {
	case "local":
		if !meta.IsDefined("storage", "path") {
			c.Storage.Path, err = databasePath(runtime.GOOS)
			if err != nil {
				return c, err
			}
		}
		if c.Storage.Path == "" {
			return c, errors.New("storage.path 不能为空")
		}
		if c.Server.PublicURL != "" {
			if err := checkEndpointURL(c.Server.PublicURL, false); err != nil {
				return c, errors.New("server.public_url 必须是无凭据和查询参数的 HTTPS 地址，仅回环可使用 HTTP")
			}
		}
		if err := c.CheckOAuth(); err != nil {
			return c, err
		}
	case "remote":
		if c.Auth.OAuth.Enabled {
			return c, errors.New("remote 模式暂不支持 OAuth，请使用静态 Token")
		}
		if err := checkEndpointURL(c.Remote.URL, false); err != nil {
			return c, errors.New("remote.url 必须是无凭据和查询参数的 HTTPS 地址，仅回环可使用 HTTP")
		}
	default:
		return c, errors.New("mode 必须为 local 或 remote")
	}
	return c, nil
}

func loopback(host string) bool { return host == "localhost" || net.ParseIP(host).IsLoopback() }

func checkEndpointURL(raw string, allowQuery bool) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return errors.New("invalid url")
	}
	if !allowQuery && u.RawQuery != "" {
		return errors.New("query not allowed")
	}
	if !(u.Scheme == "https" || u.Scheme == "http" && loopback(u.Hostname())) {
		return errors.New("https required")
	}
	return nil
}

// CheckOAuth 校验启用的 OAuth 资源服务器配置，强制要求外部规范地址和单人白名单。
func (c Config) CheckOAuth() error {
	if !c.Auth.OAuth.Enabled {
		return nil
	}
	if err := checkEndpointURL(c.Server.PublicURL, false); err != nil {
		return errors.New("启用 OAuth 时必须配置有效的 server.public_url（HTTPS，仅回环允许 HTTP）")
	}
	if err := checkEndpointURL(c.Auth.OAuth.Issuer, false); err != nil {
		return errors.New("启用 OAuth 时必须配置有效的 auth.oauth.issuer（HTTPS，仅回环允许 HTTP）")
	}
	if c.Auth.OAuth.JWKSURL != "" {
		if err := checkEndpointURL(c.Auth.OAuth.JWKSURL, true); err != nil {
			return errors.New("auth.oauth.jwks_url 必须是无凭据的 HTTPS 地址，仅回环允许 HTTP")
		}
	}
	if len(c.Auth.OAuth.AllowedSubjects) == 0 {
		return errors.New("启用 OAuth 时必须配置至少一个 auth.oauth.allowed_subjects")
	}
	for _, sub := range c.Auth.OAuth.AllowedSubjects {
		if sub == "" {
			return errors.New("auth.oauth.allowed_subjects 不能包含空值")
		}
	}
	for _, sc := range c.Auth.OAuth.RequiredScopes {
		if sc == "" || strings.ContainsAny(sc, " \t\r\n") {
			return errors.New("auth.oauth.required_scopes 不能包含空值或空白字符")
		}
	}
	return nil
}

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

// OptionalToken 在启用 OAuth 时按需读取可选的静态 Token，未显式配置来源且环境变量为空时返回空串。
func (c Config) OptionalToken() (string, error) {
	if !c.Auth.OAuth.Enabled || c.staticTokenExplicit || c.Auth.File != "" {
		return c.Token()
	}
	if c.Auth.Env == "" {
		return "", nil
	}
	value := os.Getenv(c.Auth.Env)
	if value == "" {
		return "", nil
	}
	if strings.ContainsAny(value, " \t\r\n") {
		return "", errors.New("缺少有效的 Learning Wiki Token")
	}
	return value, nil
}

// Token 按需读取非空凭据，拒绝其他用户可访问的文件。
func (c Config) Token() (string, error) {
	value := os.Getenv(c.Auth.Env)
	if c.Auth.File != "" {
		if runtime.GOOS == "windows" {
			return "", errors.New("Windows 暂不支持 token_file，请使用 token_env 指定凭据环境变量")
		}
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
