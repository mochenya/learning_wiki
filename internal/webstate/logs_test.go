package webstate

import (
	"path/filepath"
	"testing"
	"time"

	"learningwiki/internal/audit"
)

func TestAccessLogRetention(t *testing.T) {
	ctx := t.Context()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "web.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Unix(1000000, 0)
	for _, age := range []time.Duration{24*time.Hour + time.Second, 24 * time.Hour, time.Minute} {
		if err := store.RecordAccessLog(ctx, AccessLog{Path: "/api/v1/doubts", Actor: "anonymous"}, 1, now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	store.PruneAccessLogs(ctx, 1, now)
	page, err := store.ListAccessLogs(ctx, LogQuery{})
	if err != nil || len(page.Items) != 2 || page.Items[1].ID != 2 {
		t.Fatalf("清理后日志 %+v，错误 %v", page, err)
	}
}

func TestRecordMCPCallNilCreatedConceptsAndPagination(t *testing.T) {
	ctx := t.Context()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "web.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := store.RecordMCPCall(ctx, audit.MCPCall{
		Tool: "get_context", Transport: "stdio", Status: "success", DurationMS: 12,
	}); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := store.db.QueryRowContext(ctx, "SELECT created_concepts FROM mcp_tool_calls LIMIT 1").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw != "[]" {
		t.Fatalf("created_concepts = %q, want []", raw)
	}

	if err := store.RecordMCPCall(ctx, audit.MCPCall{
		Tool: "upsert_session", Transport: "streamable_http", IP: "203.0.113.10", Status: "success", DurationMS: 25,
		Action: "created", TargetID: "s_1", CreatedConcepts: []string{"go-testing"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordMCPCall(ctx, audit.MCPCall{
		Tool: "upsert_session", Transport: "streamable_http", IP: "203.0.113.10", Status: "business_error", ProblemCode: "INVALID_INPUT", DurationMS: 5,
	}); err != nil {
		t.Fatal(err)
	}

	p1, err := store.ListMCPCalls(ctx, LogQuery{Tool: "upsert_session", Limit: 1})
	if err != nil || len(p1.Items) != 1 || p1.NextCursor == "" || p1.Items[0].Status != "business_error" {
		t.Fatalf("page 1 = (%+v, %v)", p1, err)
	}
	p2, err := store.ListMCPCalls(ctx, LogQuery{Tool: "upsert_session", Limit: 1, Cursor: p1.NextCursor})
	if err != nil || len(p2.Items) != 1 || p2.NextCursor != "" || len(p2.Items[0].CreatedConcepts) != 1 || p2.Items[0].CreatedConcepts[0] != "go-testing" {
		t.Fatalf("page 2 = (%+v, %v)", p2, err)
	}
}
