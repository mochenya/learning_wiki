package webstate

import (
	"path/filepath"
	"testing"
	"time"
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
