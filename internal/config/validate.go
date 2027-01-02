package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"

	"learningwiki/internal/logging"
)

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
		if c.Web.Enabled || c.Web.StatePath != "" {
			if _, err := c.WebStatePath(); err != nil {
				return err
			}
		}
		if c.Server.PublicURL != "" {
			if err := CheckEndpointURL(c.Server.PublicURL, false); err != nil {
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
		if err := CheckEndpointURL(c.Remote.URL, false); err != nil {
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

// IsLoopbackListen 判断监听地址是否仅绑定回环地址。
func IsLoopbackListen(listen string) bool {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return false
	}
	return loopback(host)
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.Unmap().IsLoopback()
}

// CheckEndpointURL 校验外部端点地址，要求无凭据与片段且使用 HTTPS（仅回环地址允许 HTTP）。
// allowQuery 为 false 时拒绝包含查询参数的地址。
func CheckEndpointURL(raw string, allowQuery bool) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return errors.New("invalid url")
	}
	if !allowQuery && u.RawQuery != "" {
		return errors.New("query not allowed")
	}
	if u.Scheme == "https" || u.Scheme == "http" && loopback(u.Hostname()) {
		return nil
	}
	return errors.New("https required")
}

// CheckOAuth 校验启用的 OAuth 资源服务器配置，强制要求外部规范地址和单人白名单。
func (c Config) CheckOAuth() error {
	if !c.Auth.OAuth.Enabled {
		return nil
	}
	if err := CheckEndpointURL(c.Server.PublicURL, false); err != nil {
		return errors.New("启用 OAuth 时必须配置有效的 server.public_url（HTTPS，仅回环允许 HTTP）")
	}
	if err := CheckEndpointURL(c.Auth.OAuth.Issuer, false); err != nil {
		return errors.New("启用 OAuth 时必须配置有效的 auth.oauth.issuer（HTTPS，仅回环允许 HTTP）")
	}
	if c.Auth.OAuth.JWKSURL != "" {
		if err := CheckEndpointURL(c.Auth.OAuth.JWKSURL, true); err != nil {
			return errors.New("auth.oauth.jwks_url 必须是无凭据的 HTTPS 地址，仅回环允许 HTTP")
		}
	}
	if len(c.Auth.OAuth.AllowedSubjects) == 0 {
		return errors.New("启用 OAuth 时必须配置至少一个 auth.oauth.allowed_subjects")
	}
	for _, sub := range c.Auth.OAuth.AllowedSubjects {
		if strings.TrimSpace(sub) == "" {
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

// CheckListener 校验监听地址格式与 TLS 证书、私钥是否成对配置。
func (c Config) CheckListener() error {
	if _, _, err := net.SplitHostPort(c.Server.Listen); err != nil {
		return err
	}
	if (c.Server.Cert == "") != (c.Server.Key == "") {
		return errors.New("TLS 证书和私钥需同时配置")
	}
	return nil
}
