package webstate

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStoreSessionsSettingsAndLogs(t *testing.T) {
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "web.db")
	store, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()

	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	// 1. 默认设置与局部更新校验。
	got, err := store.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if got.AllowAnonymous || !got.HideSourceLocator || got.SessionTTLDays != 14 {
		t.Fatalf("unexpected defaults: %+v", got)
	}

	allow := true
	ttl := 30
	title := "My Wiki"
	updated, changes, err := store.PatchSettings(ctx, SettingsPatch{
		AllowAnonymous: &allow,
		SessionTTLDays: &ttl,
		SiteTitle:      &title,
	}, now)
	if err != nil {
		t.Fatalf("PatchSettings: %v", err)
	}
	if !updated.AllowAnonymous || updated.SessionTTLDays != 30 || updated.SiteTitle != "My Wiki" || len(changes) != 3 {
		t.Fatalf("unexpected patch result: %+v changes=%v", updated, changes)
	}
	badTTL := 999
	if _, _, err := store.PatchSettings(ctx, SettingsPatch{SessionTTLDays: &badTTL}, now); err == nil {
		t.Fatal("expected error for out-of-range session_ttl_days")
	}

	// 2. 会话签发、指纹校验、节流更新与踢设备。
	fp1 := TokenFingerprint("master-secret-1")
	fp2 := TokenFingerprint("master-secret-2")
	raw1, s1, err := store.CreateSession(ctx, CreateSessionInput{
		TokenFP:    fp1,
		DeviceName: "宿舍主力机",
		UserAgent:  "Mozilla/5.0 Chrome/130.0",
		IP:         "203.0.113.10",
		TTL:        24 * time.Hour,
	}, now)
	if err != nil {
		t.Fatalf("CreateSession 1: %v", err)
	}
	renamed, ok, err := store.RenameSession(ctx, s1.ID, "我的 Arch 笔记本", []string{fp1}, now.Add(30*time.Second))
	if err != nil || !ok || renamed.DeviceName != "我的 Arch 笔记本" || renamed.UserAgent != "Mozilla/5.0 Chrome/130.0" {
		t.Fatalf("RenameSession = (%+v, %v, %v)", renamed, ok, err)
	}
	raw2, s2, err := store.CreateSession(ctx, CreateSessionInput{
		TokenFP:    fp1,
		DeviceName: "Safari · iPhone",
		IP:         "203.0.113.11",
		TTL:        24 * time.Hour,
	}, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("CreateSession 2: %v", err)
	}

	looked, ok, err := store.LookupSession(ctx, raw1, []string{fp1}, now.Add(2*time.Minute))
	if err != nil || !ok || looked.ID != s1.ID {
		t.Fatalf("LookupSession = (%+v, %v, %v)", looked, ok, err)
	}

	// 同 IP 且未满 5 分钟应跳过写库。
	if err := store.TouchSession(ctx, looked, "203.0.113.10", now.Add(3*time.Minute), 5*time.Minute); err != nil {
		t.Fatalf("TouchSession skip: %v", err)
	}
	afterSkip, ok, _ := store.LookupSession(ctx, raw1, []string{fp1}, now.Add(3*time.Minute))
	if !ok || afterSkip.LastSeenUnix != looked.LastSeenUnix {
		t.Fatalf("expected throttled touch to skip update")
	}

	// IP 变更应立即更新。
	if err := store.TouchSession(ctx, looked, "198.51.100.8", now.Add(3*time.Minute), 5*time.Minute); err != nil {
		t.Fatalf("TouchSession ip change: %v", err)
	}
	afterIP, ok, _ := store.LookupSession(ctx, raw1, []string{fp1}, now.Add(3*time.Minute))
	if !ok || afterIP.LastIP != "198.51.100.8" {
		t.Fatalf("expected IP updated, got %+v", afterIP)
	}

	list, err := store.ListSessions(ctx, s1.ID, []string{fp1}, now.Add(4*time.Minute))
	if err != nil || len(list) != 2 {
		t.Fatalf("ListSessions = (%+v, %v)", list, err)
	}
	var foundCurrent bool
	for _, item := range list {
		if item.ID == s1.ID && item.Current {
			foundCurrent = true
		}
	}
	if !foundCurrent {
		t.Fatalf("expected s1 marked current: %+v", list)
	}

	// 空指纹集合应与 LookupSession 一致，视为无有效会话。
	if _, ok, err := store.RenameSession(ctx, s1.ID, "不应改名", nil, now.Add(4*time.Minute)); err != nil || ok {
		t.Fatalf("RenameSession empty validFPs = (%v, %v), want (false, nil)", ok, err)
	}
	if emptyList, err := store.ListSessions(ctx, s1.ID, nil, now.Add(4*time.Minute)); err != nil || len(emptyList) != 0 {
		t.Fatalf("ListSessions empty validFPs = (%+v, %v), want empty", emptyList, err)
	}

	// 踢掉其他设备。
	revoked, err := store.RevokeOtherSessions(ctx, s1.ID)
	if err != nil || revoked != 1 {
		t.Fatalf("RevokeOtherSessions = (%d, %v)", revoked, err)
	}
	if _, ok, err := store.LookupSession(ctx, raw2, []string{fp1}, now.Add(5*time.Minute)); err != nil || ok {
		t.Fatalf("expected s2 revoked, got ok=%v err=%v", ok, err)
	}
	if ok, err := store.RevokeSession(ctx, s2.ID); err != nil || ok {
		t.Fatalf("expected already-deleted s2 to return false, got (%v, %v)", ok, err)
	}

	// 主密钥轮换（指纹变化）后，旧会话必须立即失效。
	if _, ok, err := store.LookupSession(ctx, raw1, []string{fp2}, now.Add(5*time.Minute)); err != nil || ok {
		t.Fatalf("expected rotated master token to invalidate session, ok=%v err=%v", ok, err)
	}

	// 3. 审计与访问日志游标分页。
	for i := 0; i < 3; i++ {
		if err := store.RecordAuthEvent(ctx, AuthEvent{
			Event: "login_ok", IP: "203.0.113.10", UserAgent: "UA", SessionID: s1.ID,
		}, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatalf("RecordAuthEvent: %v", err)
		}
		if err := store.RecordAccessLog(ctx, AccessLog{
			IP: "203.0.113.10", Actor: "anonymous", Method: "GET", Path: "/api/v1/sessions", Status: 200, UserAgent: "UA",
		}, 30, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatalf("RecordAccessLog: %v", err)
		}
	}
	p1, err := store.ListAccessLogs(ctx, LogQuery{Actor: "anonymous", Limit: 2})
	if err != nil || len(p1.Items) != 2 || p1.NextCursor == "" {
		t.Fatalf("page 1 = (%+v, %v)", p1, err)
	}
	p2, err := store.ListAccessLogs(ctx, LogQuery{Actor: "anonymous", Limit: 2, Cursor: p1.NextCursor})
	if err != nil || len(p2.Items) != 1 || p2.NextCursor != "" {
		t.Fatalf("page 2 = (%+v, %v)", p2, err)
	}
	ep, err := store.ListAuthEvents(ctx, LogQuery{Event: "login_ok", Limit: 2})
	if err != nil || len(ep.Items) != 2 || ep.NextCursor == "" {
		t.Fatalf("events page = (%+v, %v)", ep, err)
	}
}
