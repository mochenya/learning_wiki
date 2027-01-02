package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	// EnvListen 覆盖配置文件中的常驻服务监听地址。
	EnvListen = "LEARNINGWIKI_LISTEN"
	// EnvPublicURL 覆盖配置文件中的对外规范地址。
	EnvPublicURL = "LEARNINGWIKI_PUBLIC_URL"
	// EnvTrustedProxies 覆盖配置文件中的受信任代理列表（逗号分隔的 IP 或 CIDR）。
	EnvTrustedProxies = "LEARNINGWIKI_TRUSTED_PROXIES"
	// EnvWebEnabled 覆盖配置文件中的 Web UI 同端口启用开关（true/false/1/0）。
	EnvWebEnabled = "LEARNINGWIKI_WEB_ENABLED"
)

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
	if err := applyEnvOverrides(&c); err != nil {
		return c, err
	}
	normalizeConfig(&c)
	if err := expandPaths(&c); err != nil {
		return c, err
	}
	// 保留未配置的来源。旧配置若显式写了空值，沿用原先要求默认变量的语义。
	if c.Auth.File == "" && c.Auth.Env == "" && (meta.IsDefined("auth", "token_env") || meta.IsDefined("auth", "token_file")) {
		c.Auth.Env = defaultTokenEnv
	}
	if c.Mode == "local" && !meta.IsDefined("storage", "path") {
		c.Storage.Path, err = databasePath(runtime.GOOS)
		if err != nil {
			return c, err
		}
	}
	if err := c.Validate(); err != nil {
		return c, err
	}
	return c, nil
}

func applyEnvOverrides(c *Config) error {
	if v := strings.TrimSpace(os.Getenv(EnvListen)); v != "" {
		c.Server.Listen = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvPublicURL)); v != "" {
		c.Server.PublicURL = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvTrustedProxies)); v != "" {
		raw := strings.Split(v, ",")
		proxies := make([]string, 0, len(raw))
		for _, item := range raw {
			if item = strings.TrimSpace(item); item != "" {
				proxies = append(proxies, item)
			}
		}
		if len(proxies) == 0 {
			return fmt.Errorf("%s 不能为空或仅包含分隔符", EnvTrustedProxies)
		}
		c.Server.TrustedProxies = proxies
	}
	if v := strings.TrimSpace(os.Getenv(EnvWebEnabled)); v != "" {
		enabled, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("%s 无效: 仅支持 true、false、1、0", EnvWebEnabled)
		}
		c.Web.Enabled = enabled
	}
	return nil
}

func expandPaths(c *Config) error {
	for _, path := range []*string{&c.Auth.File, &c.Storage.Path, &c.Server.Cert, &c.Server.Key, &c.Web.StatePath} {
		v, err := expand(*path)
		if err != nil {
			return err
		}
		*path = v
	}
	return nil
}

func trimStrings(values []string) []string {
	cloned := slices.Clone(values)
	for i := range cloned {
		cloned[i] = strings.TrimSpace(cloned[i])
	}
	return cloned
}

func normalizeConfig(c *Config) {
	c.Mode = strings.TrimSpace(c.Mode)
	c.Storage.Path = strings.TrimSpace(c.Storage.Path)
	c.Server.Listen = strings.TrimSpace(c.Server.Listen)
	c.Server.PublicURL = strings.TrimSpace(c.Server.PublicURL)
	c.Server.Cert = strings.TrimSpace(c.Server.Cert)
	c.Server.Key = strings.TrimSpace(c.Server.Key)
	c.Server.TrustedProxies = trimStrings(c.Server.TrustedProxies)
	c.Remote.URL = strings.TrimSpace(c.Remote.URL)
	c.Auth.Env = strings.TrimSpace(c.Auth.Env)
	c.Auth.File = strings.TrimSpace(c.Auth.File)
	c.Auth.OAuth.Issuer = strings.TrimSpace(c.Auth.OAuth.Issuer)
	c.Auth.OAuth.JWKSURL = strings.TrimSpace(c.Auth.OAuth.JWKSURL)
	c.Auth.OAuth.AllowedSubjects = trimStrings(c.Auth.OAuth.AllowedSubjects)
	c.Auth.OAuth.RequiredScopes = trimStrings(c.Auth.OAuth.RequiredScopes)
	c.Web.StatePath = strings.TrimSpace(c.Web.StatePath)
	c.Log.Level = strings.ToLower(strings.TrimSpace(c.Log.Level))
	c.Log.Format = strings.ToLower(strings.TrimSpace(c.Log.Format))
}

// Save 校验配置后原子写回目标 TOML 文件，不写入明文凭据。
func Save(custom string, c Config) error {
	target, err := Path(custom)
	if err != nil {
		return err
	}
	normalizeConfig(&c)
	if c.Mode == "" {
		c.Mode = "local"
	}
	if c.Server.Listen == "" {
		c.Server.Listen = "127.0.0.1:8765"
	}
	// 在副本上展开路径后再校验，写回 TOML 时仍保留用户原始的 ~/ 路径。
	check := c
	if err := expandPaths(&check); err != nil {
		return err
	}
	if check.Mode == "local" && check.Storage.Path == "" {
		check.Storage.Path, err = databasePath(runtime.GOOS)
		if err != nil {
			return err
		}
		c.Storage.Path = check.Storage.Path
	}
	if err := check.Validate(); err != nil {
		return err
	}
	if err := check.CheckListener(); err != nil {
		return err
	}

	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(c); err != nil {
		return err
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*.toml")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0600); err != nil && runtime.GOOS != "windows" {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}
