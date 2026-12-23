package transport

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"learningwiki/internal/sqlite"
	"learningwiki/internal/webstate"
)

func TestHealthAndReadyEndpoints(t *testing.T) {
	t.Run("healthz stays 200 without auth or ready check", func(t *testing.T) {
		h, err := NewHTTPHandler(t.Context(), newTestMCPServer(t), HTTPOptions{
			StaticToken: "lw_secret",
		})
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(h)
		defer srv.Close()

		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/healthz", nil)
		req.Header.Set("Origin", "https://monitor.example.com")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /healthz = %d, want 200", resp.StatusCode)
		}
		if got := resp.Header.Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
			t.Fatalf("Content-Type = %q, want application/json", got)
		}
		if string(body) != `{"status":"ok"}` {
			t.Fatalf("body = %q, want {\"status\":\"ok\"}", string(body))
		}

		headReq, _ := http.NewRequest(http.MethodHead, srv.URL+"/healthz", nil)
		headResp, err := srv.Client().Do(headReq)
		if err != nil {
			t.Fatal(err)
		}
		defer headResp.Body.Close()
		headBody, _ := io.ReadAll(headResp.Body)
		if headResp.StatusCode != http.StatusOK || len(headBody) != 0 {
			t.Fatalf("HEAD /healthz = %d body=%q, want 200 empty", headResp.StatusCode, string(headBody))
		}

		postResp, err := srv.Client().Post(srv.URL+"/healthz", "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		postResp.Body.Close()
		if postResp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("POST /healthz = %d, want 405", postResp.StatusCode)
		}

		// 不应削弱 /mcp 的鉴权。
		mcpResp, err := srv.Client().Post(srv.URL+"/mcp", "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		mcpResp.Body.Close()
		if mcpResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("POST /mcp without bearer = %d, want 401", mcpResp.StatusCode)
		}
	})

	t.Run("readyz maps error to 503 without leaking details and sets timeout", func(t *testing.T) {
		var sawDeadline bool
		var remaining time.Duration
		checkErr := errors.New("/secret/path/learningwiki.db: locked")
		h, err := NewHTTPHandler(t.Context(), newTestMCPServer(t), HTTPOptions{
			StaticToken: "lw_secret",
			ReadyCheck: func(ctx context.Context) error {
				deadline, ok := ctx.Deadline()
				sawDeadline = ok
				if ok {
					remaining = time.Until(deadline)
				}
				return checkErr
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(h)
		defer srv.Close()

		resp, err := srv.Client().Get(srv.URL + "/readyz")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("GET /readyz = %d, want 503", resp.StatusCode)
		}
		if string(body) != `{"status":"unavailable"}` {
			t.Fatalf("body = %q, want {\"status\":\"unavailable\"}", string(body))
		}
		if !sawDeadline || remaining <= 0 || remaining > readyCheckTimeout {
			t.Fatalf("deadline ok=%v remaining=%v, want within (0, %v]", sawDeadline, remaining, readyCheckTimeout)
		}

		// /healthz 在依赖不可用时仍应保持 200。
		healthResp, err := srv.Client().Get(srv.URL + "/healthz")
		if err != nil {
			t.Fatal(err)
		}
		healthResp.Body.Close()
		if healthResp.StatusCode != http.StatusOK {
			t.Fatalf("GET /healthz with failing ready check = %d, want 200", healthResp.StatusCode)
		}
	})

	t.Run("readyz checks sqlite and webstate ping", func(t *testing.T) {
		ctx := t.Context()
		dir := t.TempDir()
		db, err := sqlite.Open(ctx, filepath.Join(dir, "learningwiki.db"), true)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		ws, err := webstate.Open(ctx, filepath.Join(dir, "web.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer ws.Close()

		h, err := NewHTTPHandler(ctx, newTestMCPServer(t), HTTPOptions{
			StaticToken: "lw_secret",
			ReadyCheck: func(ctx context.Context) error {
				if err := db.Ping(ctx); err != nil {
					return err
				}
				return ws.Ping(ctx)
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewServer(h)
		defer srv.Close()

		resp, err := srv.Client().Get(srv.URL + "/readyz")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /readyz (open dbs) = %d, want 200", resp.StatusCode)
		}

		// 关闭 web.db 后应立即返回 503。
		_ = ws.Close()
		failResp, err := srv.Client().Get(srv.URL + "/readyz")
		if err != nil {
			t.Fatal(err)
		}
		failResp.Body.Close()
		if failResp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("GET /readyz (closed web.db) = %d, want 503", failResp.StatusCode)
		}
	})
}
