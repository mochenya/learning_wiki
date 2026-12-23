// Package web 提供面向浏览器的 Web API v1、有状态会话鉴权与静态页面托管。
package web

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ClientIP 按受信任反代白名单提取客户端真实 IP，拒绝客户端直连伪造转发头。
func ClientIP(r *http.Request, trusted []netip.Prefix) string {
	peerHost, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peerHost = strings.TrimSpace(r.RemoteAddr)
	}
	peerHost = strings.Trim(peerHost, "[]")
	peerIP, err := netip.ParseAddr(peerHost)
	if err != nil {
		return peerHost
	}
	peerIP = peerIP.Unmap()
	if !isTrustedIP(peerIP, trusted) {
		return peerIP.String()
	}

	if raw := strings.TrimSpace(r.Header.Get("X-Real-IP")); raw != "" {
		if ip, err := netip.ParseAddr(strings.Trim(raw, "[]")); err == nil {
			return ip.Unmap().String()
		}
	}

	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := strings.Trim(strings.TrimSpace(parts[i]), "[]")
			ip, err := netip.ParseAddr(candidate)
			if err != nil {
				break
			}
			ip = ip.Unmap()
			if !isTrustedIP(ip, trusted) {
				return ip.String()
			}
		}
	}
	return peerIP.String()
}

func isTrustedIP(ip netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// ParseDeviceName 从 User-Agent 提取简洁可读的设备与浏览器名称。
func ParseDeviceName(ua string) string {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return "Unknown Device"
	}
	low := strings.ToLower(ua)

	browser := "Browser"
	switch {
	case strings.Contains(low, "edg/"):
		browser = "Edge"
	case strings.Contains(low, "opr/") || strings.Contains(low, "opera"):
		browser = "Opera"
	case strings.Contains(low, "firefox/"):
		browser = "Firefox"
	case strings.Contains(low, "chrome/") || strings.Contains(low, "crios/"):
		browser = "Chrome"
	case strings.Contains(low, "safari/"):
		browser = "Safari"
	case strings.Contains(low, "curl/"):
		browser = "curl"
	}

	osName := ""
	switch {
	case strings.Contains(low, "iphone"):
		osName = "iPhone"
	case strings.Contains(low, "ipad"):
		osName = "iPad"
	case strings.Contains(low, "android"):
		osName = "Android"
	case strings.Contains(low, "mac os x") || strings.Contains(low, "macintosh"):
		osName = "macOS"
	case strings.Contains(low, "windows"):
		osName = "Windows"
	case strings.Contains(low, "linux"):
		osName = "Linux"
	}

	if osName == "" {
		return browser
	}
	return browser + " · " + osName
}
