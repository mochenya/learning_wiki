package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"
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
	for _, p := range []*string{&c.Auth.File, &c.Storage.Path, &c.Server.Cert, &c.Server.Key, &c.Web.StatePath} {
		*p, err = expand(*p)
		if err != nil {
			return c, err
		}
	}
	if c.Auth.File != "" && c.Auth.Env != "" {
		return c, errors.New("token_env 和 token_file 只能配置一个")
	}
	// 保留未配置的来源。旧配置若显式写了空值，沿用原先要求默认变量的语义。
	if c.Auth.File == "" && c.Auth.Env == "" && (meta.IsDefined("auth", "token_env") || meta.IsDefined("auth", "token_file")) {
		c.Auth.Env = defaultTokenEnv
	}
	normalizeConfig(&c)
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

func normalizeConfig(c *Config) {
	c.Mode = strings.TrimSpace(c.Mode)
	c.Storage.Path = strings.TrimSpace(c.Storage.Path)
	c.Server.Listen = strings.TrimSpace(c.Server.Listen)
	c.Server.PublicURL = strings.TrimSpace(c.Server.PublicURL)
	c.Server.Cert = strings.TrimSpace(c.Server.Cert)
	c.Server.Key = strings.TrimSpace(c.Server.Key)
	for i := range c.Server.TrustedProxies {
		c.Server.TrustedProxies[i] = strings.TrimSpace(c.Server.TrustedProxies[i])
	}
	c.Remote.URL = strings.TrimSpace(c.Remote.URL)
	c.Auth.Env = strings.TrimSpace(c.Auth.Env)
	c.Auth.File = strings.TrimSpace(c.Auth.File)
	c.Auth.OAuth.Issuer = strings.TrimSpace(c.Auth.OAuth.Issuer)
	c.Auth.OAuth.JWKSURL = strings.TrimSpace(c.Auth.OAuth.JWKSURL)
	for i := range c.Auth.OAuth.AllowedSubjects {
		c.Auth.OAuth.AllowedSubjects[i] = strings.TrimSpace(c.Auth.OAuth.AllowedSubjects[i])
	}
	for i := range c.Auth.OAuth.RequiredScopes {
		c.Auth.OAuth.RequiredScopes[i] = strings.TrimSpace(c.Auth.OAuth.RequiredScopes[i])
	}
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
	check := c
	for _, p := range []*string{&check.Auth.File, &check.Storage.Path, &check.Server.Cert, &check.Server.Key, &check.Web.StatePath} {
		*p, err = expand(*p)
		if err != nil {
			return err
		}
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
			os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0600); err != nil && runtime.GOOS != "windows" {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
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
