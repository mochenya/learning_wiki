package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"testing/slogtest"
)

func TestContextHandlerCompliesWithSlogtest(t *testing.T) {
	var buf bytes.Buffer
	h := ContextHandler{Handler: slog.NewJSONHandler(&buf, nil)}

	results := func() []map[string]any {
		var out []map[string]any
		for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
			if len(line) == 0 {
				continue
			}
			var m map[string]any
			if err := json.Unmarshal(line, &m); err != nil {
				t.Fatalf("unmarshal log line %q: %v", string(line), err)
			}
			out = append(out, m)
		}
		return out
	}

	if err := slogtest.TestHandler(h, results); err != nil {
		t.Fatalf("slogtest.TestHandler failed: %v", err)
	}
}

func TestContextHandlerInjectsRequestIDAfterWith(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, Options{Level: "debug", Format: "json"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	child := logger.With("component", "web")
	ctx := WithRequestID(t.Context(), "req-abc12345")

	child.InfoContext(ctx, "hello", "status", 200)

	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &entry); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if entry["component"] != "web" {
		t.Fatalf("component = %v, want web", entry["component"])
	}
	if entry["request_id"] != "req-abc12345" {
		t.Fatalf("request_id = %v, want req-abc12345", entry["request_id"])
	}
	if entry["msg"] != "hello" {
		t.Fatalf("msg = %v, want hello", entry["msg"])
	}
}

func TestContextHandlerDoesNotDuplicateExplicitRequestID(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, Options{Format: "json"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithRequestID(t.Context(), "req-from-ctx")
	logger.InfoContext(ctx, "explicit", "request_id", "req-explicit")

	line := buf.String()
	if strings.Count(line, `"request_id"`) != 1 {
		t.Fatalf("expected single request_id key, got: %s", line)
	}
	if !strings.Contains(line, `"request_id":"req-explicit"`) {
		t.Fatalf("expected explicit request_id to win, got: %s", line)
	}
}

func TestParseAndResolveOptions(t *testing.T) {
	t.Setenv(EnvLevel, "DEBUG")
	t.Setenv(EnvFormat, "TEXT")

	opts := ResolveOptions("warn", "json")
	if opts.Level != "DEBUG" || opts.Format != "TEXT" {
		t.Fatalf("ResolveOptions = %+v, want env override", opts)
	}

	var buf bytes.Buffer
	logger, err := New(&buf, opts)
	if err != nil {
		t.Fatalf("New with text/debug: %v", err)
	}
	logger.DebugContext(context.Background(), "trace", "k", "v")
	if !strings.Contains(buf.String(), "level=DEBUG") || !strings.Contains(buf.String(), "msg=trace") {
		t.Fatalf("unexpected text output: %q", buf.String())
	}

	if _, err := New(&buf, Options{Level: "verbose"}); err == nil {
		t.Fatal("expected error for invalid level")
	}
	if _, err := New(&buf, Options{Format: "xml"}); err == nil {
		t.Fatal("expected error for invalid format")
	}
}

func TestSanitizeRequestIDAndSecretRedaction(t *testing.T) {
	valid := []string{"12345678", "req_abc-123.XYZ", strings.Repeat("a", 64)}
	for _, in := range valid {
		got, ok := SanitizeRequestID(" " + in + " ")
		if !ok || got != in {
			t.Fatalf("SanitizeRequestID(%q) = (%q, %v), want valid", in, got, ok)
		}
	}
	invalid := []string{"", "short", "bad\nid-1234", "bad id 1234", "bad$char123", strings.Repeat("a", 65)}
	for _, in := range invalid {
		if got, ok := SanitizeRequestID(in); ok {
			t.Fatalf("SanitizeRequestID(%q) = (%q, true), want invalid", in, got)
		}
	}

	var buf bytes.Buffer
	logger, _ := New(&buf, Options{Format: "json"})
	s := Secret("lw_top_secret_value")
	logger.Info("check secret", "token", s, "fmt", fmt.Sprint(s))
	if strings.Contains(buf.String(), "lw_top_secret_value") {
		t.Fatalf("secret leaked in log: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "[REDACTED]") {
		t.Fatalf("expected [REDACTED] in log: %s", buf.String())
	}
}

func TestStdErrorLoggerBridge(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, Options{Level: "warn", Format: "json"})
	if err != nil {
		t.Fatal(err)
	}
	stdLog := NewStdErrorLogger(logger.With("component", "http_server"))
	stdLog.Println("tls handshake error")

	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &entry); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if entry["level"] != "WARN" || entry["component"] != "http_server" || entry["msg"] != "tls handshake error" {
		t.Fatalf("unexpected bridged log entry: %+v", entry)
	}
}
