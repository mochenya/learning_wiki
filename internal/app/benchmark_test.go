package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"learningwiki/internal/domain"
	"learningwiki/internal/sqlite"
)

// 用一个事务准备可重复的模拟库，基准只计量调用方实际执行一次业务请求的成本。
func benchmarkService(b *testing.B, n int) *Service {
	b.Helper()
	ctx := b.Context()
	db, err := sqlite.Open(ctx, filepath.Join(b.TempDir(), "bench.db"), true)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = db.Close() })
	err = db.Transact(ctx, false, false, func(tx *sqlite.Tx) error {
		for _, c := range []domain.Concept{
			{ID: "cs", Title: "计算机", Level: "domain", Parents: []string{}},
			{ID: "go", Title: "Go", Level: "topic", Parents: []string{"cs"}},
			{ID: "db", Title: "数据库", Level: "topic", Parents: []string{"cs"}},
		} {
			if err := tx.SaveConcept(ctx, c); err != nil {
				return err
			}
		}
		for i := range n {
			ts := time.Unix(1700000000+int64(i), 0).UTC().Format(time.RFC3339)
			s := domain.Session{
				ID: fmt.Sprintf("s-%05d", i), Title: "Go 事务与连接", Source: domain.Source{Provider: "codex"},
				Recap: "讨论数据库连接与事务边界", Covered: []string{"事务", "连接池"}, Focus: []string{"回滚场景"},
				Expressions: []domain.Expression{{ID: "e1", Kind: "prediction", Statement: "我猜连接会被复用。"}},
				Doubts:      []domain.Doubt{{ID: "d1", Status: "partial", Point: "事务失败后连接会怎样？", Ref: "e1"}},
				Links:       []domain.Link{{ID: "go"}, {ID: "db"}}, Times: domain.Times{Created: ts, Updated: ts},
			}
			if i%100 == 0 {
				s.Title = "上下文取消与连接"
			}
			if err := tx.SaveSession(ctx, s); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
	svc, err := New(db)
	if err != nil {
		b.Fatal(err)
	}
	return svc
}

func BenchmarkWiki(b *testing.B) {
	for _, n := range []int{1000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			svc := benchmarkService(b, n)
			for _, tc := range []struct{ name, input string }{
				{"get_context", `{"query":"上下文取消"}`},
				{"list_sessions", `{"limit":20}`},
				{"list_doubts", `{"limit":20}`},
				{"get_concept", `{"id":"go"}`},
				{"upsert_session", `{"id":"s-00001","title":"连接复用"}`},
			} {
				b.Run(tc.name, func(b *testing.B) {
					input := json.RawMessage(tc.input)
					other := json.RawMessage(`{"id":"s-00001","title":"事务回滚"}`)
					for b.Loop() {
						if _, err := svc.Call(b.Context(), tc.name, input, false); err != nil {
							b.Fatal(err)
						}
						if tc.name == "upsert_session" {
							// 交替写入不同值，避免只测到 unchanged 分支。
							input, other = other, input
						}
					}
				})
			}
		})
	}
}
