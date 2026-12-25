package webstate

import (
	"path/filepath"
	"testing"
	"time"
)

func TestConcurrentSettingsChanges(t *testing.T) {
	ctx := t.Context()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "web.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	type result struct {
		settings Settings
		changes  []string
		err      error
	}
	const requests = 8
	results := make(chan result, requests)
	start := make(chan struct{})
	for range requests {
		go func() {
			<-start
			allow := true
			settings, changes, err := store.PatchSettings(ctx, SettingsPatch{AllowAnonymous: &allow}, time.Now())
			results <- result{settings, changes, err}
		}()
	}
	close(start)
	count := 0
	for range requests {
		r := <-results
		if r.err != nil || !r.settings.AllowAnonymous {
			t.Errorf("更新失败 %v，结果 %+v", r.err, r.settings)
		}
		count += len(r.changes)
	}
	if count != 1 {
		t.Fatalf("相同并发补丁只应产生一次审计变更，实际 %d", count)
	}
}
