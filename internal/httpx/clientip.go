// Package httpx 统一常驻 HTTP 和本机 Web 的连接及请求元信息处理。
package httpx

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"learningwiki/internal/logging"
)

// ClientIP 返回访客 IP 和直连方是否可信，只有可信代理可以提供转发头。
func ClientIP(r *http.Request, trusted []netip.Prefix) (string, bool) {
	peerHost, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peerHost = strings.TrimSpace(r.RemoteAddr)
	}
	peerHost = strings.Trim(peerHost, "[]")
	peerIP, err := netip.ParseAddr(peerHost)
	if err != nil {
		return peerHost, false
	}
	peerIP = peerIP.Unmap()
	if !isTrustedIP(peerIP, trusted) {
		return peerIP.String(), false
	}

	if raw := strings.TrimSpace(r.Header.Get("X-Real-IP")); raw != "" {
		if ip, err := netip.ParseAddr(strings.Trim(raw, "[]")); err == nil {
			return ip.Unmap().String(), true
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
				return ip.String(), true
			}
		}
	}
	return peerIP.String(), true
}

func isTrustedIP(ip netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// RequestID 仅接收可信反向代理传递且格式有效的请求 ID。
func RequestID(r *http.Request, trustedPeer bool) string {
	if trustedPeer {
		if id, ok := logging.SanitizeRequestID(r.Header.Get("X-Request-Id")); ok {
			return id
		}
	}
	return logging.NewRequestID()
}
