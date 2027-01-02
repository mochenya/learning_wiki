package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"learningwiki/internal/app"
	"learningwiki/internal/domain"
)

type failedOutput struct{ writes int }

func (w *failedOutput) Write([]byte) (int, error) {
	w.writes++
	return 0, io.ErrClosedPipe
}

func TestDisplayStopsAfterOutputFailure(t *testing.T) {
	for _, tc := range []struct {
		action string
		data   any
	}{
		{"get_session", domain.Session{Title: "并发", Recap: "互斥锁"}},
		{"tree", []app.ConceptSummary{{ID: "a"}, {ID: "b"}}},
		{"list_sessions", struct{}{}},
	} {
		t.Run(tc.action, func(t *testing.T) {
			w := new(failedOutput)
			if err := display(w, tc.action, tc.data, false); !errors.Is(err, io.ErrClosedPipe) || w.writes != 1 {
				t.Fatalf("输出尝试 %d 次，错误 %v", w.writes, err)
			}
		})
	}
}

func TestDisplayHumanFormatsLocalAndRemote(t *testing.T) {
	toRemote := func(v any) any {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var m any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	ctxResult := app.ContextResult{
		Concepts:          []app.ConceptSummary{{ID: "k8s", Title: "Kubernetes"}},
		ConceptsTruncated: true,
		SourceSessions:    []app.SessionRef{{ID: "s-1", Title: "Pod 入门"}},
		Sessions: []app.SessionSummary{{
			SessionRef:  app.SessionRef{ID: "s-1", Title: "Pod 入门"},
			Started:     "2026-01-01T10:00:00Z",
			Covered:     []string{"Pod 生命周期"},
			Focus:       []string{"重启策略"},
			Expressions: []app.Thought{{Kind: "reasoning", Statement: "Pod 是最小调度单元"}},
			OpenDoubts:  2,
		}},
	}
	for _, tc := range []struct {
		name  string
		input any
	}{
		{"local", ctxResult},
		{"remote", toRemote(ctxResult)},
	} {
		t.Run("get_context/"+tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := display(&buf, "get_context", tc.input, false); err != nil {
				t.Fatal(err)
			}
			out := buf.String()
			for _, want := range []string{
				"概念  Kubernetes [k8s]",
				"仅展示部分概念，可用 concept find 继续查找",
				"同一来源  Pod 入门 [s-1]",
				"Pod 入门 [s-1] 2026-01-01T10:00:00Z",
				"待解决 2",
				"我的表达（经整理） [reasoning] Pod 是最小调度单元",
			} {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %q in:\n%s", want, out)
				}
			}
			if strings.Contains(out, "\n来源 ") || strings.Contains(out, "\n创建 ") {
				t.Fatalf("summary output should not include full-session metadata:\n%s", out)
			}
		})
	}

	fullSession := domain.Session{
		ID:          "s-2",
		Title:       "互斥锁",
		Started:     "2026-01-02T10:00:00Z",
		Source:      domain.Source{Provider: "codex", SessionID: "th-1", URL: "https://example.com/1"},
		Recap:       "讨论锁竞争",
		Covered:     []string{"Mutex"},
		Focus:       []string{"饥饿模式"},
		Expressions: []domain.Expression{{ID: "e1", Kind: "restatement", Statement: "写锁会阻塞读锁"}},
		Doubts:      []domain.Doubt{{ID: "d1", Status: "unresolved", Point: "公平性", Ref: "e1"}},
		Links:       []domain.Link{{ID: "go-concurrency", Note: "同步原语"}},
		Times:       domain.Times{Created: "2026-01-02T10:01:00Z", Updated: "2026-01-02T10:02:00Z"},
	}
	var sessionBuf bytes.Buffer
	if err := display(&sessionBuf, "get_session", toRemote(fullSession), false); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"来源 codex th-1 https://example.com/1",
		"创建 2026-01-02T10:01:00Z 更新 2026-01-02T10:02:00Z",
		"讨论锁竞争",
		"我的表达（经整理） [restatement] e1 写锁会阻塞读锁",
		"关联表达 e1",
		"go-concurrency 同步原语",
	} {
		if !strings.Contains(sessionBuf.String(), want) {
			t.Fatalf("missing %q in:\n%s", want, sessionBuf.String())
		}
	}

	var doubtBuf bytes.Buffer
	doubts := app.Page[app.DoubtSummary]{
		Items: []app.DoubtSummary{{
			SessionID:    "s-2",
			SessionTitle: "互斥锁",
			Doubt:        domain.Doubt{ID: "d1", Status: "unresolved", Point: "公平性"},
			Expression:   &domain.Expression{ID: "e1", Statement: "写锁会阻塞读锁"},
		}},
		NextCursor: "cur-1",
	}
	if err := display(&doubtBuf, "list_doubts", toRemote(doubts), false); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[unresolved] 互斥锁  s-2/d1  公平性", "我的表达（经整理） 写锁会阻塞读锁", "下一页 --cursor cur-1"} {
		if !strings.Contains(doubtBuf.String(), want) {
			t.Fatalf("missing %q in:\n%s", want, doubtBuf.String())
		}
	}

	var upsertBuf bytes.Buffer
	if err := display(&upsertBuf, "upsert_session", app.SessionResult{
		ChangeResult: app.ChangeResult{ID: "s-3", Action: "created"},
		Created:      []string{"k8s"},
		Preview:      true,
		Fields:       []string{"title", "recap"},
	}, false); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"仅预览 title, recap", "created s-3", "新概念 k8s"} {
		if !strings.Contains(upsertBuf.String(), want) {
			t.Fatalf("missing %q in:\n%s", want, upsertBuf.String())
		}
	}
}

func TestToFlagHelpPerCommand(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"session", "list", "--help"}, "终点时间（不含）"},
		{[]string{"update", "--help"}, "指定发布版本，例如 0.1.1"},
	} {
		var out, errBuf bytes.Buffer
		if err := Run(t.Context(), tc.args, nil, &out, &errBuf); err != nil {
			t.Fatalf("%v: %v (%s)", tc.args, err, errBuf.String())
		}
		if !strings.Contains(out.String(), tc.want) {
			t.Fatalf("%v help missing %q:\n%s", tc.args, tc.want, out.String())
		}
	}
}
