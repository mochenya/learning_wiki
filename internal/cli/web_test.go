package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"learningwiki/internal/app"
	"learningwiki/internal/sqlite"
	"learningwiki/internal/transport"
	"learningwiki/internal/web"
	"learningwiki/internal/webstate"
)

func TestMCPAndWebCoexistOnSameHTTPHandler(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := sqlite.Open(ctx, filepath.Join(dir, "learningwiki.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	svc, err := app.New(db)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := webstate.Open(ctx, filepath.Join(dir, "web.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	webHandler, err := web.NewHandler(web.Options{
		Caller:      svc,
		State:       ws,
		Mode:        "local",
		StaticToken: "lw_coexist_token",
	})
	if err != nil {
		t.Fatal(err)
	}
	mux, err := transport.NewHTTPHandler(ctx, transport.Server(svc, transport.ServerOptions{}), transport.HTTPOptions{
		StaticToken: "lw_coexist_token",
		WebHandler:  webHandler,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// 1. /mcp 仍然强制 Bearer 鉴权。
	mcpResp, err := srv.Client().Post(srv.URL+"/mcp", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	mcpResp.Body.Close()
	if mcpResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("/mcp without bearer = %d, want 401", mcpResp.StatusCode)
	}

	// 2. /api/v1/meta 与登录走 Web Handler。
	metaResp, err := srv.Client().Get(srv.URL + "/api/v1/meta")
	if err != nil {
		t.Fatal(err)
	}
	defer metaResp.Body.Close()
	if metaResp.StatusCode != http.StatusOK {
		t.Fatalf("/api/v1/meta = %d, want 200", metaResp.StatusCode)
	}
	var meta map[string]any
	if err := json.NewDecoder(metaResp.Body).Decode(&meta); err != nil {
		t.Fatal(err)
	}
	if meta["authenticated"] != false || meta["can_login"] != true {
		t.Fatalf("unexpected meta: %+v", meta)
	}
}

func TestWebCLILocalCommandBootstrapFlow(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("APPDATA", filepath.Join(dir, "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(dir, "Local"))
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("LEARNINGWIKI_CONFIG", "")
	t.Setenv("LEARNINGWIKI_TOKEN", "")

	var initOut, initErr bytes.Buffer
	if err := Run(t.Context(), []string{"init"}, nil, &initOut, &initErr); err != nil {
		t.Fatalf("init: %v %s", err, initErr.String())
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	pr, pw := make(chan string, 1), &lineSniffer{ch: make(chan string, 1)}
	go func() {
		line := <-pw.ch
		pr <- line
	}()

	var stderrBuf syncBuffer
	errCh := make(chan error, 1)
	go func() {
		errCh <- Run(ctx, []string{"web", "--listen", "127.0.0.1:0", "--no-open"}, nil, pw, &stderrBuf)
	}()

	var bootstrapURL string
	select {
	case line := <-pr:
		idx := strings.Index(line, "http://")
		if idx < 0 {
			t.Fatalf("unexpected output: %q", line)
		}
		bootstrapURL = strings.TrimSpace(line[idx:])
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for learningwiki web startup URL")
	}

	jar, _ := cookiejar.New(nil)
	tr := &http.Transport{}
	defer tr.CloseIdleConnections()
	client := &http.Client{Jar: jar, Transport: tr}
	resp, err := client.Get(bootstrapURL)
	if err != nil {
		t.Fatalf("GET bootstrap URL: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("bootstrap final status = %d, want 200", resp.StatusCode)
	}

	baseURL := bootstrapURL[:strings.Index(bootstrapURL, "/auth/local")]
	metaResp, err := client.Get(baseURL + "/api/v1/meta")
	if err != nil {
		t.Fatalf("GET /api/v1/meta: %v", err)
	}
	var meta map[string]any
	decodeErr := json.NewDecoder(metaResp.Body).Decode(&meta)
	_, _ = io.Copy(io.Discard, metaResp.Body)
	metaResp.Body.Close()
	if decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if meta["authenticated"] != true || meta["can_manage_config"] != true {
		t.Fatalf("expected authenticated local admin meta, got %+v", meta)
	}
	for _, endpoint := range []string{"info", "update"} {
		res, err := client.Get(baseURL + "/api/v1/system/" + endpoint)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", endpoint, res.StatusCode)
		}
	}
	res, err := client.Post(baseURL+"/api/v1/system/restart", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("无更新时不应允许重启: %d", res.StatusCode)
	}
	// 关闭客户端预建/空闲连接，避免 net/http Shutdown 因 StateNew 宽限期多等 5 秒。
	client.CloseIdleConnections()

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("web command shutdown error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for web command shutdown")
	}

	rawErr := stderrBuf.String()
	_, code, _ := strings.Cut(bootstrapURL, "code=")
	if code != "" && strings.Contains(rawErr, code) {
		t.Fatalf("bootstrap code leaked in stderr logs:\n%s", rawErr)
	}
	for _, want := range []string{`"msg":"web server listening"`, `"msg":"web request"`, `"msg":"web server shutting down"`, `"msg":"web server stopped"`} {
		if !strings.Contains(rawErr, want) {
			t.Fatalf("expected %s in stderr logs, got:\n%s", want, rawErr)
		}
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type lineSniffer struct {
	buf  bytes.Buffer
	sent bool
	ch   chan string
}

func (l *lineSniffer) Write(p []byte) (int, error) {
	l.buf.Write(p)
	if !l.sent && strings.Contains(l.buf.String(), "\n") {
		l.sent = true
		l.ch <- l.buf.String()
	}
	return len(p), nil
}
