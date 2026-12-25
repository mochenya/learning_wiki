package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"learningwiki/internal/domain"
	"learningwiki/internal/sqlite"
)

func setup(t *testing.T) *Service {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s, err := New(db)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func fixture(t *testing.T, name string) json.RawMessage {
	t.Helper()
	b, err := os.ReadFile("../../docs/examples/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func call(t *testing.T, s *Service, name string, in any) any {
	t.Helper()
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Call(t.Context(), name, raw, false)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSessionTimeline(t *testing.T) {
	s := setup(t)
	var cs []map[string]any
	if err := json.Unmarshal(fixture(t, "concepts"), &cs); err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		delete(c, "updated_at")
	}
	call(t, s, "upsert_concept", map[string]any{"concepts": cs})
	ids := map[string]string{}
	for _, v := range []string{"rust", "stack", "agent-memory", "docker"} {
		r := call(t, s, "upsert_session", fixture(t, v+".create")).(SessionResult)
		ids[v] = r.ID
	}
	var patch map[string]any
	if err := json.Unmarshal(fixture(t, "stack.update"), &patch); err != nil {
		t.Fatal(err)
	}
	patch["id"] = ids["stack"]
	detail := func() domain.Session {
		return call(t, s, "get_session", map[string]string{"id": ids["stack"]}).(domain.Session)
	}
	original := detail()
	var updated string
	for _, want := range []string{"updated", "unchanged"} {
		r := call(t, s, "upsert_session", patch).(SessionResult)
		if r.Action != want {
			t.Fatal(r)
		}
		got := detail()
		if want == "unchanged" && got.Updated != updated {
			t.Fatalf("重放补丁改变了更新时间 %s -> %s", updated, got.Updated)
		}
		updated = got.Updated
		if got.Source != original.Source || got.Started != original.Started || len(got.Expressions) != 4 || len(got.Covered) != 6 || got.Doubts[1].Ref != "e4" || got.Doubts[1].Status != "unknown" {
			t.Fatal(got)
		}
	}
	if d := call(t, s, "list_doubts", struct{}{}).(Page[DoubtSummary]); len(d.Items) != 1 || d.Items[0].SessionID != ids["agent-memory"] {
		t.Fatal(d)
	}
	for _, q := range []string{"栈", "借用", "user.age", "提前销毁"} {
		out := call(t, s, "get_context", map[string]string{"query": q}).(ContextResult)
		rows := out.Sessions
		if len(rows) == 0 {
			t.Fatal(q)
		}
		if q == "user.age" && (rows[0].ID != ids["rust"] || len(rows[0].Expressions) != 1 || rows[0].Expressions[0].Kind != "prediction" || rows[0].OpenDoubts != 0) {
			t.Fatal(rows)
		}
	}
	if r := call(t, s, "list_sessions", map[string]string{"concept_id": "computer-systems"}).(Page[SessionSummary]); len(r.Items) != 2 {
		t.Fatal(r)
	}
	raw, _ := json.Marshal(call(t, s, "get_concept", map[string]string{"id": "rust-memory-layout"}))
	var c struct{ Related []RelatedConcept }
	if err := json.Unmarshal(raw, &c); err != nil || len(c.Related) != 2 || c.Related[0].Count != 1 || c.Related[1].Count != 1 {
		t.Fatal(string(raw))
	}
}

func TestAtomicWrite(t *testing.T) {
	s := setup(t)
	raw := fixture(t, "pod.create")
	if _, err := s.Call(t.Context(), "upsert_session", raw, true); err != nil {
		t.Fatal(err)
	}
	var in map[string]any
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	in["concepts"] = []map[string]string{{"id": "absent"}}
	bad, _ := json.Marshal(in)
	if _, err := s.Call(t.Context(), "upsert_session", bad, false); err == nil {
		t.Fatal("accepted missing concept")
	}
	if all := call(t, s, "find_concepts", struct{}{}).(Page[ConceptSummary]); len(all.Items) != 0 {
		t.Fatal(all)
	}
	r := call(t, s, "upsert_session", raw).(SessionResult)
	if len(r.Created) != 2 || r.ID == "" {
		t.Fatal(r)
	}
	for _, test := range []struct{ input, code string }{
		{`{"title":null}`, "INVALID_INPUT"},
		{`{"unknown":1}`, "INVALID_INPUT"},
		{`{} {}`, "INVALID_INPUT"},
		{`{"id":"` + r.ID + `","user_expressions":[{"id":"e1","kind":"prediction","statement":"改写"}]}`, "EXPRESSION_CONFLICT"},
		{`{"id":"` + r.ID + `","doubts":[{"id":"d1","status":"partial","point":"问题","ref":"e9"}]}`, "INVALID_REFERENCE"},
	} {
		_, err := s.Call(t.Context(), "upsert_session", []byte(test.input), false)
		var p *domain.Problem
		if !errors.As(err, &p) || p.Code != test.code {
			t.Errorf("%s: %v", test.input, err)
		}
	}
	if _, err := s.Call(t.Context(), "upsert_concept", []byte(`{"concepts":[{"id":"kubernetes","level":"topic","parent_ids":["kubernetes-pod"]}]}`), false); err == nil {
		t.Fatal("accepted cycle")
	}
}
