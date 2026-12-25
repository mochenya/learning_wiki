package app

import (
	"encoding/json"
	"errors"
	"testing"

	"learningwiki/internal/domain"
	"learningwiki/internal/sqlite"
)

func TestTimelineCursor(t *testing.T) {
	s := setup(t)
	ctx := t.Context()
	seed := func(sessions ...domain.Session) {
		t.Helper()
		err := s.store.Transact(ctx, false, false, func(tx *sqlite.Tx) error {
			for _, item := range sessions {
				if err := tx.SaveSession(ctx, item); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	const stamp = "2026-01-01T00:00:00.000000001Z"
	seed(
		domain.Session{ID: "s-b", Times: domain.Times{Created: stamp}, Doubts: []domain.Doubt{{ID: "d1", Status: "partial"}}},
		domain.Session{ID: "s-a", Started: "2026-01-01T08:00:00.000000001+08:00", Source: domain.Source{Provider: "codex"},
			Expressions: []domain.Expression{{ID: "e1", Statement: "也许是这样。"}},
			Doubts: []domain.Doubt{
				{ID: "d1", Status: "resolved"}, {ID: "d2", Status: "partial", Ref: "e1"},
				{ID: "d3", Status: "unknown"}, {ID: "d4", Status: "unresolved"},
			}},
		domain.Session{ID: "s-c", Started: "2026-01-01T00:00:00Z"},
	)
	first := call(t, s, "list_sessions", map[string]int{"limit": 1}).(Page[SessionSummary])
	if len(first.Items) != 1 || first.Items[0].ID != "s-a" || first.NextCursor == "" {
		t.Fatal(first)
	}
	doubts := call(t, s, "list_doubts", map[string]int{"limit": 1}).(Page[DoubtSummary])
	if len(doubts.Items) != 1 || doubts.Items[0].Doubt.ID != "d2" || doubts.Items[0].Expression == nil || doubts.Items[0].Expression.ID != "e1" || doubts.NextCursor == "" {
		t.Fatal(doubts)
	}
	// 旧客户端的数字游标仍能使用。
	legacy := call(t, s, "list_sessions", map[string]string{"cursor": "MQ"}).(Page[SessionSummary])
	if len(legacy.Items) != 2 || legacy.Items[0].ID != "s-b" {
		t.Fatal(legacy)
	}
	// 翻页之间新增更近的记录。下一页仍从原来的时间和 ID 继续。
	const later = "2026-01-01T00:00:01Z"
	seed(domain.Session{ID: "s-new", Started: later, Doubts: []domain.Doubt{{ID: "d1", Status: "partial"}}})
	next := call(t, s, "list_sessions", map[string]string{"cursor": first.NextCursor}).(Page[SessionSummary])
	if len(next.Items) != 2 || next.Items[0].ID != "s-b" || next.Items[0].Started != "" || next.Items[1].ID != "s-c" || next.NextCursor != "" {
		t.Fatal(next)
	}
	more := call(t, s, "list_doubts", map[string]any{"cursor": doubts.NextCursor, "limit": 2}).(Page[DoubtSummary])
	if len(more.Items) != 2 || more.Items[0].Doubt.ID != "d4" || more.Items[1].SessionID != "s-b" || more.NextCursor != "" {
		t.Fatal(more)
	}
	period := call(t, s, "list_sessions", map[string]string{"from": stamp, "to": later}).(Page[SessionSummary])
	if len(period.Items) != 2 || period.Items[0].ID != "s-a" || period.Items[1].ID != "s-b" {
		t.Fatal(period)
	}
	for _, cursor := range []string{"!", doubts.NextCursor} {
		in, err := json.Marshal(map[string]string{"cursor": cursor})
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.Call(ctx, "list_sessions", in, false)
		var problem *domain.Problem
		if !errors.As(err, &problem) || problem.Field != "cursor" {
			t.Fatal(err)
		}
	}
}

func TestConceptScopeAndDirectCooccurrence(t *testing.T) {
	s := setup(t)
	ctx := t.Context()
	err := s.store.Transact(ctx, false, false, func(tx *sqlite.Tx) error {
		for _, c := range []domain.Concept{
			{ID: "cs", Title: "计算机"}, {ID: "db", Title: "数据库", Parents: []string{"cs"}},
			{ID: "os", Title: "系统", Parents: []string{"cs"}}, {ID: "lock", Title: "锁", Parents: []string{"os", "db"}},
		} {
			if err := tx.SaveConcept(ctx, c); err != nil {
				return err
			}
		}
		for _, item := range []domain.Session{
			{ID: "s-a", Source: domain.Source{Provider: "codex"}, Links: []domain.Link{{ID: "db"}, {ID: "lock"}}},
			{ID: "s-b", Source: domain.Source{Provider: "chatgpt"}, Links: []domain.Link{{ID: "lock"}, {ID: "os"}}},
			{ID: "s-c", Source: domain.Source{Provider: "codex"}, Links: []domain.Link{{ID: "os"}}},
		} {
			item.Started = "2026-01-01T00:00:00Z"
			if err := tx.SaveSession(ctx, item); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	detail := call(t, s, "get_concept", map[string]string{"id": "db"}).(ConceptDetail)
	if detail.SessionCount != 2 || len(detail.Related) != 1 || detail.Related[0].ID != "lock" || detail.Related[0].Count != 1 {
		t.Fatal(detail)
	}
	page := call(t, s, "list_sessions", map[string]any{"concept_id": "cs", "query": "锁", "source": domain.Source{Provider: "codex"}}).(Page[SessionSummary])
	if len(page.Items) != 1 || page.Items[0].ID != "s-a" {
		t.Fatal(page)
	}
}
