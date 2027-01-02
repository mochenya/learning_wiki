package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"learningwiki/internal/app"
	"learningwiki/internal/config"
	"learningwiki/internal/domain"
	"learningwiki/internal/sqlite"
	"learningwiki/internal/transport"
)

func TestStdioProcess(t *testing.T) {
	if os.Getenv("LW_STDIO_HELPER") != "1" {
		return
	}
	if err := Run(t.Context(), []string{"mcp", "stdio"}, os.Stdin, os.Stdout, os.Stderr); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestEntrypoints(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("APPDATA", filepath.Join(dir, "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(dir, "Local"))
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("LEARNINGWIKI_CONFIG", "")
	t.Setenv("LEARNINGWIKI_TOKEN", "")
	run := func(args ...string) any {
		t.Helper()
		var out, diag bytes.Buffer
		if err := Run(ctx, append([]string{"--json"}, args...), nil, &out, &diag); err != nil {
			t.Fatalf("%v: %s", args, diag.String())
		}
		// 与 MCP SDK 的 StructuredContent 一致，保留 JSON 数字的原始精度。
		decoder := json.NewDecoder(&out)
		decoder.UseNumber()
		var v any
		if err := decoder.Decode(&v); err != nil {
			t.Fatal(err)
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			t.Fatalf("%v: 期望只输出一个 JSON 值，后续解码结果为 %v", args, err)
		}
		return v
	}
	path := run("init").(string)
	run("session", "upsert", "--file", "../../docs/examples/pod.create.json")
	want := run("context", "Pod")
	backup := filepath.Join(dir, "snapshot.db")
	run("backup", backup)
	restored, err := sqlite.Open(ctx, backup, false)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	err = restored.Transact(ctx, true, false, func(tx *sqlite.Tx) error {
		matches, err := tx.Sessions(ctx, []string{"pod"}, nil, domain.Source{})
		if err == nil && len(matches) != 1 {
			t.Fatalf("备份检索得到 %d 条", len(matches))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStdioProcess$")
	command.Env = append(os.Environ(), "LW_STDIO_HELPER=1")
	command.Stderr = os.Stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 8 {
		t.Fatalf("tools: %v %v", tools, err)
	}
	for _, tool := range tools.Tools {
		wantReadOnly := !strings.HasPrefix(tool.Name, "upsert_")
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint != wantReadOnly || tool.Annotations.IdempotentHint != (tool.Name != "upsert_session") {
			t.Errorf("%s 工具注解与调用语义不一致", tool.Name)
		}
	}
	got, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_context", Arguments: map[string]string{"query": "Pod"}})
	if err != nil || !reflect.DeepEqual(got.StructuredContent, want) {
		t.Fatalf("stdio: %v %v", got, err)
	}

	db, err := sqlite.Open(ctx, path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service, err := app.New(db)
	if err != nil {
		t.Fatal(err)
	}
	mcpHandler, err := transport.NewHTTPHandler(ctx, transport.Server(service, transport.ServerOptions{}), transport.HTTPOptions{StaticToken: "test-token"})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(mcpHandler)
	defer srv.Close()
	for _, tc := range []struct {
		auth, origin string
		status       int
	}{{"", "", 401}, {"Bearer wrong", "", 401}, {"Bearer test-token", "https://untrusted.invalid", 403}} {
		req, _ := http.NewRequestWithContext(ctx, "POST", srv.URL+"/mcp", strings.NewReader("{}"))
		req.Header.Set("Authorization", tc.auth)
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.status {
			t.Fatalf("%d want %d", resp.StatusCode, tc.status)
		}
	}
	remote := filepath.Join(dir, "remote.toml")
	if err = os.WriteFile(remote, []byte("mode='remote'\n[remote]\nurl='"+srv.URL+"/mcp'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEARNINGWIKI_CONFIG", remote)
	t.Setenv("LEARNINGWIKI_TOKEN", "test-token")
	run("doctor")
	if got := run("context", "Pod"); !reflect.DeepEqual(got, want) {
		t.Fatalf("HTTP: %v", got)
	}
	if got := run("concept", "tree").([]any); len(got) != 2 {
		t.Fatal(got)
	}
	if err := Run(ctx, []string{"session", "upsert", "--dry-run"}, nil, io.Discard, io.Discard); err == nil {
		t.Fatal("remote dry-run accepted")
	}
	var diag bytes.Buffer
	err = Run(ctx, []string{"--json", "session", "get", "missing"}, nil, io.Discard, &diag)
	if err == nil || !strings.Contains(diag.String(), "SESSION_NOT_FOUND") {
		t.Fatal(diag.String())
	}
}

func TestRejectInsecureConfig(t *testing.T) {
	var c config.Config
	c.Server.Listen = "0.0.0.0:8765"
	if err := c.CheckListener(); err != nil {
		t.Fatalf("non-loopback HTTP should be allowed: %v", err)
	}
	c.Server.Cert = "/tmp/cert.pem"
	if c.CheckListener() == nil {
		t.Fatal("half TLS config should be rejected")
	}
	for _, bad := range []string{"mode='remtoe'", "unexpected=1", "mode='remote'\n[remote]\nurl='http://example.com/mcp'"} {
		p := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(p, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.Load(p); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestInitPreservesReadOnlyConfig(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "data", "learningwiki.db")
	cfgPath := filepath.Join(dir, "config.toml")
	raw := "mode = 'local'\n[storage]\npath = '" + strings.ReplaceAll(dbPath, "\\", "\\\\") + "'\n"
	if err := os.WriteFile(cfgPath, []byte(raw), 0400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(cfgPath, 0600) })

	var out, diag bytes.Buffer
	if err := Run(t.Context(), []string{"--config", cfgPath, "init"}, nil, &out, &diag); err != nil {
		t.Fatalf("init with readonly config: %v (%s)", err, diag.String())
	}
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("expected db to be initialized: %v", err)
	}
}
