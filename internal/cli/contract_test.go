package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"learningwiki/internal/app"
	"learningwiki/internal/domain"
	"learningwiki/internal/sqlite"
	"learningwiki/internal/transport"
	"learningwiki/internal/web"
	"learningwiki/internal/webstate"
)

// 同一张表约束 MCP 对外声明、CLI 解析后的用例行为和实际 Web 路由。
func TestQueryContract(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte("[storage]\npath = 'wiki.db'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	db, err := sqlite.Open(t.Context(), filepath.Join(dir, "wiki.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc, err := app.New(db)
	if err != nil {
		t.Fatal(err)
	}
	state, err := webstate.Open(t.Context(), filepath.Join(dir, "web.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	allow := true
	if _, _, err := state.PatchSettings(t.Context(), webstate.SettingsPatch{AllowAnonymous: &allow}, time.Now()); err != nil {
		t.Fatal(err)
	}
	h, err := web.NewHandler(web.Options{Caller: svc, State: state, Mode: "local"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		tool, path string
		cli        []string
		max        int
	}{
		{"get_context", "context?query=go&", []string{"context", "go"}, 10},
		{"list_sessions", "sessions?", []string{"session", "list"}, 100},
		{"find_concepts", "concepts?", []string{"concept", "list"}, 100},
		{"list_doubts", "doubts?", []string{"doubt", "list"}, 100},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			var schema struct {
				Properties map[string]struct{ Minimum, Maximum int }
			}
			for _, tool := range svc.Tools() {
				if tool.Name == tc.tool {
					if err := json.Unmarshal(tool.Schema, &schema); err != nil {
						t.Fatal(err)
					}
				}
			}
			if limit := schema.Properties["limit"]; limit.Minimum != 1 || limit.Maximum != tc.max {
				t.Errorf("MCP limit = %+v，期望 1..%d", limit, tc.max)
			}
			for _, n := range []int{tc.max, tc.max + 1} {
				want := 200
				if n > tc.max {
					want = 422
				}
				var stderr bytes.Buffer
				args := append([]string{"--json", "--config", cfgPath}, tc.cli...)
				err := Run(t.Context(), append(args, "--limit", strconv.Itoa(n)), nil, io.Discard, &stderr)
				if (err != nil) != (n > tc.max) {
					t.Fatalf("CLI limit=%d 错误 %v", n, err)
				}
				rr := httptest.NewRecorder()
				h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/v1/"+tc.path+"limit="+strconv.Itoa(n), nil))
				if rr.Code != want {
					t.Fatalf("Web limit=%d 返回 %d %s", n, rr.Code, rr.Body)
				}
				if n > tc.max {
					for _, data := range [][]byte{stderr.Bytes(), rr.Body.Bytes()} {
						var p domain.Problem
						if json.Unmarshal(data, &p) != nil || p.Code != "INVALID_INPUT" || p.Field != "limit" {
							t.Errorf("应明确定位到 limit，得到 %s", data)
						}
					}
				}
			}
		})
	}
}

func TestRemoteDryRunContract(t *testing.T) {
	// 即使尚未连接也必须在发出请求前拒绝预览。
	_, err := (&transport.Client{}).Call(t.Context(), "upsert_session", nil, true)
	var p *domain.Problem
	if !errors.As(err, &p) || p.Code != "INVALID_INPUT" || p.Field != "dry_run" {
		t.Fatalf("远程预览错误 = %v", err)
	}
}
