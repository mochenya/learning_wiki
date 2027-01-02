package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"learningwiki/internal/app"
	"learningwiki/internal/config"
	"learningwiki/internal/logging"
	"learningwiki/internal/sqlite"
)

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func parseJSONLogs(t *testing.T, raw string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("invalid json log line %q: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func TestMCPLoggingAuthOriginReadyAndInternalError(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	var logBuf safeBuffer
	logger, err := logging.New(&logBuf, logging.Options{Level: "debug", Format: "json"})
	if err != nil {
		t.Fatal(err)
	}

	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "wiki.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := app.New(db)
	if err != nil {
		t.Fatal(err)
	}
	mcpSrv := Server(svc, ServerOptions{Logger: logger.With("component", "mcp")})

	staticSecret := "lw_super_secret_token_999"
	h, err := NewHTTPHandler(ctx, mcpSrv, HTTPOptions{
		StaticToken: staticSecret,
		PublicURL:   "https://wiki.example.com/mcp",
		TrustedProxies: []netip.Prefix{
			netip.MustParsePrefix("127.0.0.1/32"),
			netip.MustParsePrefix("::1/128"),
		},
		ReadyCheck: func(context.Context) error {
			return errors.New("db unreachable")
		},
		Logger: logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	// 1. 静态 Token 鉴权失败：记录 WARN + reason，复用受信任反代 X-Request-Id，不泄露凭据。
	req401, _ := http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{}`))
	req401.Header.Set("Authorization", "Bearer wrong_secret_candidate_123")
	req401.Header.Set("X-Request-Id", "proxy-req-123456")
	req401.Header.Set("X-Real-IP", "203.0.113.10")
	resp401, err := srv.Client().Do(req401)
	if err != nil {
		t.Fatal(err)
	}
	resp401.Body.Close()
	if resp401.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp401.StatusCode)
	}
	if got := resp401.Header.Get("X-Request-Id"); got != "proxy-req-123456" {
		t.Fatalf("X-Request-Id = %q, want proxy-req-123456", got)
	}

	// 2. 跨源拒绝（403）且非法 X-Request-Id（含空白/特殊字符）应忽略并重新生成。
	req403, _ := http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{}`))
	req403.Header.Set("Origin", "https://evil.example.net")
	req403.Header.Set("X-Request-Id", "bad id$injected!")
	resp403, err := srv.Client().Do(req403)
	if err != nil {
		t.Fatal(err)
	}
	resp403.Body.Close()
	if resp403.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp403.StatusCode)
	}
	if got := resp403.Header.Get("X-Request-Id"); got == "" || strings.Contains(got, "bad") {
		t.Fatalf("malicious X-Request-Id was not replaced: %q", got)
	}

	// 3. /readyz 失败走注入的 health logger。
	respReady, err := srv.Client().Get(srv.URL + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	respReady.Body.Close()
	if respReady.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("/readyz = %d, want 503", respReady.StatusCode)
	}

	// 4. 关闭底层数据库后调用 MCP 工具，确认记录未预期内部错误，且不泄露查询正文。
	_ = db.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0"}, nil)
	rt := &headerRoundTripper{
		base: srv.Client().Transport,
		headers: http.Header{
			"Authorization": {"Bearer " + staticSecret},
			"X-Request-Id":  {"tool-err-req-01"},
		},
	}
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   srv.URL + "/mcp",
		HTTPClient: &http.Client{Transport: rt},
	}, nil)
	if err != nil {
		t.Fatalf("mcp connect: %v", err)
	}
	defer session.Close()

	secretQuery := "机密学习笔记内容不应落日志"
	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_context",
		Arguments: map[string]any{"query": secretQuery},
	})
	if err != nil {
		t.Fatalf("CallTool transport error: %v", err)
	}
	if !res.IsError {
		t.Fatalf("expected tool error after db.Close, got %+v", res)
	}

	rawLogs := logBuf.String()
	for _, forbidden := range []string{staticSecret, "wrong_secret_candidate_123", secretQuery} {
		if strings.Contains(rawLogs, forbidden) {
			t.Fatalf("sensitive value %q leaked into logs:\n%s", forbidden, rawLogs)
		}
	}

	entries := parseJSONLogs(t, rawLogs)
	var saw401, saw403, sawReadyErr, sawToolInternalErr bool
	for _, e := range entries {
		switch e["msg"] {
		case "mcp request":
			if e["request_id"] == "proxy-req-123456" && e["level"] == "WARN" && e["reason"] == "invalid_static_token" && e["ip"] == "203.0.113.10" {
				saw401 = true
			}
			if e["level"] == "WARN" && e["reason"] == "disallowed_origin" {
				saw403 = true
			}
		case "readiness check failed":
			if e["component"] == "health" && e["level"] == "ERROR" && strings.Contains(e["error"].(string), "db unreachable") {
				sawReadyErr = true
			}
		case "mcp tool internal error":
			if e["component"] == "mcp" && e["level"] == "ERROR" && e["tool"] == "get_context" && e["request_id"] == "tool-err-req-01" && e["error"] != "" {
				sawToolInternalErr = true
			}
		}
	}
	if !saw401 || !saw403 || !sawReadyErr || !sawToolInternalErr {
		t.Fatalf("missing expected log entries: 401=%v 403=%v ready=%v toolErr=%v\nlogs:\n%s",
			saw401, saw403, sawReadyErr, sawToolInternalErr, rawLogs)
	}
}

func TestOAuthRejectReasonLoggingWithoutTokenLeak(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	var logBuf safeBuffer
	logger, err := logging.New(&logBuf, logging.Options{Level: "debug", Format: "json"})
	if err != nil {
		t.Fatal(err)
	}
	idp := newFakeIdP(t)
	publicURL := "https://wiki.example.com/mcp"

	h, err := NewHTTPHandler(ctx, newTestMCPServer(t), HTTPOptions{
		PublicURL: publicURL,
		OAuth: config.OAuthConfig{
			Enabled:         true,
			Issuer:          idp.server.URL,
			AllowedSubjects: []string{"user-allowed"},
		},
		HTTPClient: idp.server.Client(),
		Logger:     logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	now := time.Now()
	badSubToken := idp.sign(t, idp.key, jwt.MapClaims{
		"iss": idp.server.URL,
		"sub": "user-intruder",
		"aud": publicURL,
		"exp": now.Add(5 * time.Minute).Unix(),
	})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+badSubToken)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}

	rawLogs := logBuf.String()
	if strings.Contains(rawLogs, badSubToken) {
		t.Fatalf("raw JWT leaked into logs:\n%s", rawLogs)
	}
	entries := parseJSONLogs(t, rawLogs)
	var sawReason bool
	for _, e := range entries {
		if e["msg"] == "mcp request" && e["level"] == "WARN" && e["reason"] == "subject_not_allowed" {
			sawReason = true
		}
	}
	if !sawReason {
		t.Fatalf("expected WARN mcp request with reason=subject_not_allowed, got:\n%s", rawLogs)
	}
}

type headerRoundTripper struct {
	base    http.RoundTripper
	headers http.Header
}

func (h *headerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	for k, vals := range h.headers {
		for _, v := range vals {
			clone.Header.Set(k, v)
		}
	}
	base := h.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(clone)
}
