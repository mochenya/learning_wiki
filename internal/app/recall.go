package app

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"learningwiki/internal/domain"
	"learningwiki/internal/sqlite"
)

// SessionRef 是同来源会话候选的最小标识。
type SessionRef struct {
	ID    string `json:"id" doc:"同来源候选会话 Wiki ID"`
	Title string `json:"title" doc:"同来源候选会话标题"`
}

// Thought 描述概览中挑选的少量用户表达片段。
type Thought struct {
	Kind      string `json:"kind" enum:"self_report,restatement,reasoning,prediction,challenge,application,revision" doc:"表达行为类型"`
	Statement string `json:"statement" doc:"保留原发生顺序的关键表达片段"`
}

// SessionSummary 描述 list_sessions 与 get_context 返回的会话概览。
type SessionSummary struct {
	SessionRef
	Started     string    `json:"started_at,omitempty" format:"date-time" doc:"已知对话开始时间（RFC3339，未知时省略）"`
	Covered     []string  `json:"ai_covered_range" doc:"AI 展开讲解的主题范围"`
	Focus       []string  `json:"user_focus_range" doc:"用户局部关注的焦点范围"`
	Expressions []Thought `json:"user_expressions" doc:"按相关性挑选的 0~2 条原有表达（恢复原顺序，不作为补丁底稿）"`
	OpenDoubts  int       `json:"open_doubts" doc:"整场 unresolved 与 partial 疑惑数（不含 unknown，为 0 不代表全部已解决）"`
	score       int
}

// ContextResult 描述 get_context 召回的精简目录、相关会话与同来源候选。
type ContextResult struct {
	Sessions          []SessionSummary `json:"sessions" doc:"按问题相关性排序的会话概览"`
	SourceSessions    []SessionRef     `json:"source_sessions" doc:"与请求来源定位符匹配的同对话候选主线"`
	Concepts          []ConceptSummary `json:"concepts" doc:"精简概念目录（含命中会话概念及必要父级）"`
	ConceptsTruncated bool             `json:"concepts_truncated" doc:"为 true 表示概念库中仍有未返回的节点"`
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

func summaries(list []domain.Session, terms []string) []SessionSummary {
	result := []SessionSummary{}
	for _, s := range list {
		r := SessionSummary{SessionRef: SessionRef{s.ID, s.Title}, Started: s.Started, Covered: s.Covered, Focus: s.Focus, Expressions: []Thought{}}
		r.score = hits(s.Title, terms) + 2*hits(strings.Join(s.Focus, " "), terms)
		refs := map[string]int{}
		for _, d := range s.Doubts {
			if d.Status == "unresolved" || d.Status == "partial" {
				r.OpenDoubts++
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
			r.Expressions = append(r.Expressions, Thought{e.Kind, e.Statement})
		}
		result = append(result, r)
	}
	return result
}

func getContext(ctx context.Context, tx *sqlite.Tx, q QueryInput, terms []string, g domain.Graph) (ContextResult, error) {
	matches := matchConcepts(g, q, terms)
	// 来源定位只用于筛选同一对话的主线，不缩小主题召回的范围。
	sessions, err := tx.Sessions(ctx, terms, conceptIDs(matches), domain.Source{})
	if err != nil {
		return ContextResult{}, err
	}
	sortTimeline(sessions)
	return recall(ctx, tx, q, terms, g, matches, sessions)
}

func recall(ctx context.Context, tx *sqlite.Tx, q QueryInput, terms []string, g domain.Graph, matches []ConceptSummary, list []domain.Session) (ContextResult, error) {
	if q.Limit == 0 {
		q.Limit = 3
	}
	rows := summaries(list, terms)
	slices.SortStableFunc(rows, func(a, b SessionSummary) int { return cmp.Compare(b.score, a.score) })
	rows = rows[:min(q.Limit, len(rows))]
	refs := []SessionRef{}
	if q.Source.SessionID != "" || q.Source.URL != "" {
		same, err := tx.Sessions(ctx, nil, nil, q.Source)
		if err != nil {
			return ContextResult{}, err
		}
		sortTimeline(same)
		for _, s := range same {
			refs = append(refs, SessionRef{s.ID, s.Title})
		}
	}
	catalog := []ConceptSummary{}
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
		matches = matchConcepts(g, QueryInput{}, nil)
	}
	for _, c := range matches {
		include(c.ID)
	}
	return ContextResult{
		Sessions:          rows,
		SourceSessions:    refs,
		Concepts:          catalog,
		ConceptsTruncated: len(catalog) < len(g),
	}, nil
}
