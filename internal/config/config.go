// Package config 解析本地配置。只有 HTTP 入口才按需读取凭据。
package config

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"

	"learningwiki/internal/logging"
)

// OAuthConfig 配置 MCP OAuth 2.1 资源服务器（RS）的验签与单人白名单。
type OAuthConfig struct {
	Enabled         bool     `toml:"enabled" json:"enabled,omitempty" doc:"是否启用 OAuth 2.1 资源服务器模式"`
	Issuer          string   `toml:"issuer" json:"issuer,omitempty" doc:"外部授权服务器（IdP）规范 issuer URL"`
	JWKSURL         string   `toml:"jwks_url" json:"jwks_url,omitempty" doc:"可选 JWKS 地址，留空自动按 RFC 8414 / OIDC 发现"`
	AllowedSubjects []string `toml:"allowed_subjects" json:"allowed_subjects,omitempty" doc:"允许访问本知识库的个人账号 sub 白名单"`
	RequiredScopes  []string `toml:"required_scopes" json:"required_scopes,omitempty" doc:"可选 JWT 必须包含的 scope 列表"`
}

// WebConfig 控制 Web UI 入口和独立运行态数据库位置。
type WebConfig struct {
	Enabled   bool   `toml:"enabled,omitempty" json:"enabled,omitempty" doc:"learningwiki mcp http 启动时是否同端口启用 Web UI（默认 false）"`
	StatePath string `toml:"state_path,omitempty" json:"state_path,omitempty" doc:"可选自定义 web.db 路径，默认与学习库同目录"`
}

// LogConfig 控制常驻服务写往 stderr 的结构化运行日志级别与格式。
type LogConfig struct {
	Level  string `toml:"level,omitempty" json:"level,omitempty" enum:"debug,info,warn,error" doc:"运行日志最低级别（debug、info、warn、error，默认 info；可由 LEARNINGWIKI_LOG_LEVEL 覆盖）"`
	Format string `toml:"format,omitempty" json:"format,omitempty" enum:"json,text" doc:"运行日志输出格式（json 或 text，默认 json；可由 LEARNINGWIKI_LOG_FORMAT 覆盖）"`
}

// Config 只存凭据来源，可以安全展示。
type Config struct {
	Mode    string `toml:"mode" json:"mode" required:"false" enum:"local,remote" doc:"运行模式：local（本地 SQLite）或 remote（远程 MCP）"`
	Storage struct {
		Path string `toml:"path" json:"path" required:"false" doc:"本地 SQLite 学习库文件路径（local 模式）"`
	} `toml:"storage" json:"storage" required:"false"`
	Server struct {
		Listen         string   `toml:"listen" json:"listen" required:"false" doc:"常驻服务监听地址，默认 127.0.0.1:8765"`
		PublicURL      string   `toml:"public_url,omitempty" json:"public_url,omitempty" doc:"对外暴露的规范 HTTPS 地址，用于同源校验、Secure Cookie 与 OAuth aud"`
		Cert           string   `toml:"tls_cert_file,omitempty" json:"tls_cert_file,omitempty" doc:"直连公网时的 TLS 证书文件路径"`
		Key            string   `toml:"tls_key_file,omitempty" json:"tls_key_file,omitempty" doc:"直连公网时的 TLS 私钥文件路径"`
		TrustedProxies []string `toml:"trusted_proxies,omitempty" json:"trusted_proxies,omitempty" doc:"受信任反代 IP 或 CIDR 白名单，仅命中时读取 X-Real-IP / X-Forwarded-For"`
	} `toml:"server" json:"server" required:"false"`
	Remote struct {
		URL string `toml:"url,omitempty" json:"url,omitempty" doc:"远程 MCP 服务地址（remote 模式）"`
	} `toml:"remote" json:"remote" required:"false"`
	Auth struct {
		Env   string      `toml:"token_env,omitempty" json:"token_env,omitempty" doc:"读取静态凭据的环境变量名（与 token_file 互斥）"`
		File  string      `toml:"token_file,omitempty" json:"token_file,omitempty" doc:"读取静态凭据的 0600 文件路径（与 token_env 互斥）"`
		OAuth OAuthConfig `toml:"oauth,omitzero" json:"oauth,omitzero"`
	} `toml:"auth" json:"auth" required:"false"`
	Web WebConfig `toml:"web,omitzero" json:"web,omitzero" required:"false"`
	Log LogConfig `toml:"log,omitzero" json:"log,omitzero" required:"false"`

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
	for _, p := range []*string{&c.Auth.File, &c.Storage.Path, &c.Server.Cert, &c.Server.Key, &c.Web.StatePath} {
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

// Validate 校验已展开路径的配置是否合法。
func (c Config) Validate() error {
	if c.Auth.File != "" && c.Auth.Env != "" {
		return errors.New("token_env 和 token_file 只能配置一个")
	}
	if _, err := c.ParseTrustedProxies(); err != nil {
		return err
	}
	if _, err := logging.ParseLevel(c.Log.Level); err != nil {
		return fmt.Errorf("log.level 无效: %w", err)
	}
	if _, err := logging.NormalizeFormat(c.Log.Format); err != nil {
		return fmt.Errorf("log.format 无效: %w", err)
	}
	switch c.Mode {
	case "local":
		if c.Storage.Path == "" {
			return errors.New("storage.path 不能为空")
		}
		if c.Web.StatePath != "" {
			if filepath.Clean(c.Web.StatePath) == filepath.Clean(c.Storage.Path) {
				return errors.New("web.state_path 不能与 storage.path 相同")
			}
		}
		if c.Server.PublicURL != "" {
			if err := checkEndpointURL(c.Server.PublicURL, false); err != nil {
				return errors.New("server.public_url 必须是无凭据和查询参数的 HTTPS 地址，仅回环可使用 HTTP")
			}
		}
		if err := c.CheckOAuth(); err != nil {
			return err
		}
	case "remote":
		if c.Auth.OAuth.Enabled {
			return errors.New("remote 模式暂不支持 OAuth，请使用静态 Token")
		}
		if err := checkEndpointURL(c.Remote.URL, false); err != nil {
			return errors.New("remote.url 必须是无凭据和查询参数的 HTTPS 地址，仅回环可使用 HTTP")
		}
	default:
		return errors.New("mode 必须为 local 或 remote")
	}
	return nil
}

// ParseTrustedProxies 解析受信任反代 IP 或 CIDR 列表。
func (c Config) ParseTrustedProxies() ([]netip.Prefix, error) {
	if len(c.Server.TrustedProxies) == 0 {
		return nil, nil
	}
	out := make([]netip.Prefix, 0, len(c.Server.TrustedProxies))
	for _, raw := range c.Server.TrustedProxies {
		if raw == "" {
			return nil, errors.New("server.trusted_proxies 不能包含空值")
		}
		if strings.Contains(raw, "/") {
			p, err := netip.ParsePrefix(raw)
			if err != nil {
				return nil, fmt.Errorf("server.trusted_proxies 项 %q 无效: %w", raw, err)
			}
			out = append(out, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(raw)
		if err != nil {
			return nil, fmt.Errorf("server.trusted_proxies 项 %q 无效: %w", raw, err)
		}
		addr = addr.Unmap()
		out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return out, nil
}

// WebStatePath 返回独立 Web 运行态数据库路径，默认与学习库同目录。
func (c Config) WebStatePath() (string, error) {
	if c.Web.StatePath != "" {
		return expand(c.Web.StatePath)
	}
	if c.Mode == "local" && c.Storage.Path != "" {
		p, err := expand(c.Storage.Path)
		if err != nil {
			return "", err
		}
		return filepath.Join(filepath.Dir(p), "web.db"), nil
	}
	return webStatePath(runtime.GOOS)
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

// IsLoopbackListen 判断监听地址是否仅绑定回环地址。
func IsLoopbackListen(listen string) bool {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return false
	}
	return loopback(host)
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
