package app

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"learningwiki/internal/domain"
	"learningwiki/internal/sqlite"
)

type sessionRef struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type thought struct {
	Kind      string `json:"kind"`
	Statement string `json:"statement"`
}

type sessionSummary struct {
	sessionRef
	Started     string    `json:"started_at,omitempty"`
	Covered     []string  `json:"ai_covered_range"`
	Focus       []string  `json:"user_focus_range"`
	Expressions []thought `json:"user_expressions"`
	Open        int       `json:"open_doubts"`
	score       int
}

func hits(text string, terms []string) int {
	text = strings.ToLower(text)
	n := 0
	for _, term := range terms {
		if strings.Contains(text, term) {
			n++
		}
	}
	return n
}

func summaries(list []domain.Session, terms []string) []sessionSummary {
	result := []sessionSummary{}
	for _, s := range list {
		r := sessionSummary{sessionRef: sessionRef{s.ID, s.Title}, Started: s.Started, Covered: s.Covered, Focus: s.Focus, Expressions: []thought{}}
		r.score = hits(s.Title, terms) + 2*hits(strings.Join(s.Focus, " "), terms)
		refs := map[string]int{}
		for _, d := range s.Doubts {
			if d.Status == "unresolved" || d.Status == "partial" {
				r.Open++
			}
			n := hits(d.Point+" "+d.Resolution, terms)
			refs[d.Ref] += n
			r.score += 3 * n
		}
		scores := make([]int, len(s.Expressions))
		var selected []int
		for i, e := range s.Expressions {
			scores[i] = hits(e.Statement, terms) + refs[e.ID]
			r.score += 3 * scores[i]
			if len(terms) == 0 || scores[i] > 0 {
				selected = append(selected, i)
			}
		}
		// 相关性决定取舍，展示仍按原顺序，避免把修正排在原判断前。
		slices.SortFunc(selected, func(i, j int) int { return cmp.Or(cmp.Compare(scores[j], scores[i]), cmp.Compare(j, i)) })
		selected = selected[:min(len(selected), 2)]
		slices.Sort(selected)
		for _, i := range selected {
			e := s.Expressions[i]
			r.Expressions = append(r.Expressions, thought{e.Kind, e.Statement})
		}
		result = append(result, r)
	}
	return result
}

func recall(ctx context.Context, tx *sqlite.Tx, q query, terms []string, g domain.Graph, matches []conceptSummary, list []domain.Session) (any, error) {
	if q.Limit == 0 {
		q.Limit = 3
	}
	rows := summaries(list, terms)
	slices.SortStableFunc(rows, func(a, b sessionSummary) int { return cmp.Compare(b.score, a.score) })
	rows = rows[:min(q.Limit, len(rows))]
	refs := []sessionRef{}
	if q.Source.SessionID != "" || q.Source.URL != "" {
		same, err := tx.Sessions(ctx, nil, nil, q.Source)
		if err != nil {
			return nil, err
		}
		same, err = filterTimeline(same, query{}, g)
		if err != nil {
			return nil, err
		}
		for _, s := range same {
			refs = append(refs, sessionRef{s.ID, s.Title})
		}
	}
	catalog := []conceptSummary{}
	used := map[string]bool{}
	var include func(string)
	include = func(id string) {
		if used[id] || len(catalog) >= 16 {
			return
		}
		used[id] = true
		c := g[id]
		catalog = append(catalog, brief(c))
		for _, parent := range c.Parents {
			include(parent)
		}
	}
	for _, r := range rows {
		for _, s := range list {
			if s.ID == r.ID {
				for _, link := range s.Links {
					include(link.ID)
				}
				break
			}
		}
	}
	if len(g) <= 16 {
		matches = matchConcepts(g, query{}, nil)
	}
	for _, c := range matches {
		include(c.ID)
	}
	return map[string]any{"sessions": rows, "source_sessions": refs, "concepts": catalog, "concepts_truncated": len(catalog) < len(g)}, nil
}
