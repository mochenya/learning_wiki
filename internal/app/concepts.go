package app

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"learningwiki/internal/domain"
	"learningwiki/internal/sqlite"
)

type conceptSummary struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Level   string   `json:"level"`
	Parents []string `json:"parent_ids"`
}

func brief(c domain.Concept) conceptSummary { return conceptSummary{c.ID, c.Title, c.Level, c.Parents} }
func matchConcepts(g domain.Graph, q query, terms []string) []conceptSummary {
	result := []conceptSummary{}
	scores := map[string]int{}
	for _, c := range g {
		if q.Level != "" && c.Level != q.Level || q.Parent != "" && !slices.Contains(c.Parents, q.Parent) {
			continue
		}
		for _, v := range append([]string{c.ID, c.Title}, c.Aliases...) {
			if strings.EqualFold(v, q.Query) {
				scores[c.ID] += 100
			}
			scores[c.ID] += hits(v, terms)
		}
		if len(terms) == 0 || scores[c.ID] > 0 {
			result = append(result, brief(c))
		}
	}
	slices.SortFunc(result, func(a, b conceptSummary) int {
		return cmp.Or(cmp.Compare(scores[b.ID], scores[a.ID]), strings.Compare(a.ID, b.ID))
	})
	return result
}

type related struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Count int    `json:"count"`
}

func conceptDetail(ctx context.Context, tx *sqlite.Tx, g domain.Graph, id string) (any, error) {
	c, ok := g[id]
	if !ok {
		return nil, domain.Missing("id", id)
	}
	var ids []string
	for key := range descendants(g, id) {
		ids = append(ids, key)
	}
	list, err := tx.Sessions(ctx, nil, ids, domain.Source{})
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, s := range list {
		if !slices.ContainsFunc(s.Links, func(l domain.Link) bool { return l.ID == id }) {
			continue
		}
		for _, l := range s.Links {
			if l.ID != id {
				counts[l.ID]++
			}
		}
	}
	links := []related{}
	for key, n := range counts {
		links = append(links, related{key, g[key].Title, n})
	}
	slices.SortFunc(links, func(a, b related) int { return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(a.ID, b.ID)) })
	return struct {
		domain.Concept
		Children []conceptSummary `json:"children"`
		Count    int              `json:"session_count"`
		Related  []related        `json:"related"`
	}{c, matchConcepts(g, query{Parent: id}, nil), len(list), links}, nil
}
