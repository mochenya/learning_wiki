package httpx

import (
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestClientIPTrustedProxyAndSpoofing(t *testing.T) {
	trusted := []netip.Prefix{
		netip.MustParsePrefix("127.0.0.1/32"),
		netip.MustParsePrefix("::1/128"),
	}

	// 直连不可信客户端伪造转发头，必须忽略。
	r1 := httptest.NewRequest("GET", "/api/v1/meta", nil)
	r1.RemoteAddr = "198.51.100.20:54321"
	r1.Header.Set("X-Real-IP", "1.2.3.4")
	r1.Header.Set("X-Forwarded-For", "5.6.7.8, 9.10.11.12")
	if got, _ := ClientIP(r1, trusted); got != "198.51.100.20" {
		t.Fatalf("untrusted peer got %q, want 198.51.100.20", got)
	}

	// 本机不反代（trusted 为空）时，即使来自 127.0.0.1 也绝不信转发头。
	r2 := httptest.NewRequest("GET", "/api/v1/meta", nil)
	r2.RemoteAddr = "127.0.0.1:40000"
	r2.Header.Set("X-Real-IP", "8.8.8.8")
	if got, _ := ClientIP(r2, nil); got != "127.0.0.1" {
		t.Fatalf("no trusted proxy got %q, want 127.0.0.1", got)
	}

	// 受信任本机反代透传 X-Real-IP。
	r3 := httptest.NewRequest("GET", "/api/v1/meta", nil)
	r3.RemoteAddr = "127.0.0.1:40000"
	r3.Header.Set("X-Real-IP", "203.0.113.9")
	if got, _ := ClientIP(r3, trusted); got != "203.0.113.9" {
		t.Fatalf("X-Real-IP got %q, want 203.0.113.9", got)
	}

	// 受信任本机反代走 XFF 且客户端伪造最左侧 IP 时，必须从右往左取真实客户端 IP。
	r4 := httptest.NewRequest("GET", "/api/v1/meta", nil)
	r4.RemoteAddr = "[::1]:40000"
	r4.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.42, 127.0.0.1")
	if got, _ := ClientIP(r4, trusted); got != "203.0.113.42" {
		t.Fatalf("XFF right-to-left got %q, want 203.0.113.42", got)
	}
}
