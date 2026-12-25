package cli

import (
	"errors"
	"io"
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
