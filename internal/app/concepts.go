package app

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"learningwiki/internal/domain"
	"learningwiki/internal/sqlite"
)

// ConceptSummary 描述概念目录与树视图使用的精简节点信息。
type ConceptSummary struct {
	ID      string   `json:"id" doc:"概念稳定 slug ID"`
	Title   string   `json:"title" doc:"概念名称"`
	Level   string   `json:"level" enum:"domain,topic" doc:"概念层级（domain 或 topic）"`
	Parents []string `json:"parent_ids" doc:"直接父级概念 ID 列表（可多父级）"`
}

func brief(c domain.Concept) ConceptSummary { return ConceptSummary{c.ID, c.Title, c.Level, c.Parents} }
func matchConcepts(g domain.Graph, q query, terms []string) []ConceptSummary {
	result := []ConceptSummary{}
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
	slices.SortFunc(result, func(a, b ConceptSummary) int {
		return cmp.Or(cmp.Compare(scores[b.ID], scores[a.ID]), strings.Compare(a.ID, b.ID))
	})
	return result
}

// RelatedConcept 描述与当前概念在会话中直接共现的相关概念及次数。
type RelatedConcept struct {
	ID    string `json:"id" doc:"共现概念 ID"`
	Title string `json:"title" doc:"共现概念名称"`
	Count int    `json:"count" doc:"同时直接关联两者的不同学习会话数"`
}

// ConceptDetail 描述 get_concept 返回的完整专题内容、子级与共现统计。
type ConceptDetail struct {
	domain.Concept
	Children     []ConceptSummary `json:"children" doc:"直接下属子概念列表"`
	SessionCount int              `json:"session_count" doc:"包含后代概念并按会话去重聚合的关联会话总数"`
	Related      []RelatedConcept `json:"related" doc:"从真实会话直接共现推导的横向相关概念"`
}

func conceptDetail(ctx context.Context, tx *sqlite.Tx, g domain.Graph, id string) (ConceptDetail, error) {
	c, ok := g[id]
	if !ok {
		return ConceptDetail{}, domain.Missing("id", id)
	}
	var ids []string
	for key := range descendants(g, id) {
		ids = append(ids, key)
	}
	list, err := tx.Sessions(ctx, nil, ids, domain.Source{})
	if err != nil {
		return ConceptDetail{}, err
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
	links := []RelatedConcept{}
	for key, n := range counts {
		links = append(links, RelatedConcept{key, g[key].Title, n})
	}
	slices.SortFunc(links, func(a, b RelatedConcept) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(a.ID, b.ID))
	})
	return ConceptDetail{
		Concept:      c,
		Children:     matchConcepts(g, query{Parent: id}, nil),
		SessionCount: len(list),
		Related:      links,
	}, nil
}
