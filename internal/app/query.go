package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"learningwiki/internal/domain"
	"learningwiki/internal/sqlite"
)

var reads = []struct{ name, desc, fields string }{
	{"get_context", "Recall relevant learning history and reusable concept IDs once per topic. Include known source to locate existing threads.", "!query source limit"},
	{"get_session", "Read a complete session including original expression IDs and doubts before patching or reviewing it.", "!id"},
	{"list_sessions", "Browse session summaries by concept, time or source. Use get_session for details.", "query concept_id source from to limit cursor"},
	{"find_concepts", "Look up concepts by title, slug or alias. Omit query to browse the catalog.", "query parent_id level limit cursor"},
	{"get_concept", "Read a topic, its children, session count and directly related concepts.", "!id"},
	{"list_doubts", "List doubts with supporting expressions. Defaults to partial and unresolved. Request unknown separately.", "concept_id status limit cursor"},
}

func maxLimit(name string) int {
	if name == "get_context" {
		return 10
	}
	return 100
}

func querySchema(name, fields string) json.RawMessage {
	props := map[string]any{}
	required := []string{}
	for _, key := range strings.Fields(fields) {
		k := strings.TrimPrefix(key, "!")
		if k != key {
			required = append(required, k)
		}
		var spec any = map[string]any{"type": "string", "minLength": 1}
		switch k {
		case "source":
			spec = json.RawMessage(`{"type":"object","required":["provider"],"additionalProperties":false,"properties":{"provider":{"type":"string","pattern":"^[a-z][a-z0-9_-]*$"},"url":{"type":"string","minLength":1},"session_id":{"type":"string","minLength":1}}}`)
		case "level":
			spec = json.RawMessage(`{"type":"string","enum":["domain","topic"]}`)
		case "status":
			spec = json.RawMessage(`{"type":"array","minItems":1,"items":{"type":"string","enum":["partial","unresolved","resolved","unknown"]}}`)
		case "limit":
			spec = map[string]any{"type": "integer", "minimum": 1, "maximum": maxLimit(name)}
		}
		props[k] = spec
	}
	raw, _ := json.Marshal(map[string]any{"type": "object", "properties": props, "additionalProperties": false, "required": required})
	return raw
}

type query struct {
	ID, Query, Level, From, To, Cursor string
	Concept                            string `json:"concept_id"`
	Parent                             string `json:"parent_id"`
	Source                             domain.Source
	Status                             []string
	Limit                              int
}

// Page 表示游标分页响应。
type Page[T any] struct {
	Items      []T    `json:"items" doc:"当前页数据列表"`
	NextCursor string `json:"next_cursor,omitempty" doc:"下一页不透明游标，末页时省略"`
}

func paginate[T any](all []T, q query) (Page[T], error) {
	p := Page[T]{Items: []T{}}
	offset := 0
	if q.Cursor != "" {
		b, err := base64.RawURLEncoding.DecodeString(q.Cursor)
		n, e := strconv.Atoi(string(b))
		if err != nil || e != nil || n < 0 {
			return p, domain.Invalid("cursor", "请沿用上一页的 next_cursor")
		}
		offset = n
	}
	if offset >= len(all) {
		return p, nil
	}
	if q.Limit == 0 {
		q.Limit = 20
	}
	end := min(offset+q.Limit, len(all))
	p.Items = all[offset:end]
	if end < len(all) {
		p.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(end)))
	}
	return p, nil
}

func read(ctx context.Context, tx *sqlite.Tx, name string, q query) (any, error) {
	if name == "get_session" {
		return tx.Session(ctx, q.ID)
	}
	graph, err := tx.Graph(ctx)
	if err != nil {
		return nil, err
	}
	terms := strings.Fields(strings.ToLower(q.Query))
	if len(terms) > 32 || ((name == "get_context" || q.Query != "") && len(terms) == 0) {
		return nil, domain.Invalid("query", "请提供 1 至 32 个检索词")
	}
	concepts := matchConcepts(graph, q, terms)
	if name == "find_concepts" {
		return paginate(concepts, q)
	}
	if name == "get_concept" {
		return conceptDetail(ctx, tx, graph, q.ID)
	}
	ids := []string{}
	if len(terms) > 0 {
		for _, c := range concepts {
			ids = append(ids, c.ID)
		}
	}
	src := q.Source
	if name == "get_context" {
		src = domain.Source{}
	}
	sessions, err := tx.Sessions(ctx, terms, ids, src)
	if err != nil {
		return nil, err
	}
	sessions, err = filterTimeline(sessions, q, graph)
	if err != nil {
		return nil, err
	}
	switch name {
	case "list_doubts":
		return listDoubts(sessions, q)
	case "list_sessions":
		return paginate(summaries(sessions, terms), q)
	default:
		return recall(ctx, tx, q, terms, graph, concepts, sessions)
	}
}

func descendants(g domain.Graph, id string) map[string]bool {
	included := map[string]bool{id: true}
	children := map[string][]string{}
	for _, c := range g {
		for _, p := range c.Parents {
			children[p] = append(children[p], c.ID)
		}
	}
	queue := []string{id}
	for len(queue) > 0 {
		for _, child := range children[queue[0]] {
			if !included[child] {
				included[child] = true
				queue = append(queue, child)
			}
		}
		queue = queue[1:]
	}
	return included
}

func date(s domain.Session) time.Time {
	v := s.Started
	if v == "" {
		v = s.Created
	}
	t, _ := time.Parse(time.RFC3339, v)
	return t
}

func filterTimeline(all []domain.Session, q query, g domain.Graph) ([]domain.Session, error) {
	var from, to time.Time
	var err error
	if q.From != "" {
		from, err = time.Parse(time.RFC3339, q.From)
		if err != nil {
			return nil, domain.Invalid("from", "需要 RFC3339 时间")
		}
	}
	if q.To != "" {
		to, err = time.Parse(time.RFC3339, q.To)
		if err != nil || !from.Before(to) {
			return nil, domain.Invalid("to", "需要晚于起点的 RFC3339 时间")
		}
	}
	var scope map[string]bool
	if q.Concept != "" {
		scope = descendants(g, q.Concept)
	}
	result := slices.DeleteFunc(all, func(s domain.Session) bool {
		t := date(s)
		return t.Before(from) || (!to.IsZero() && !t.Before(to)) || (scope != nil && !slices.ContainsFunc(s.Links, func(l domain.Link) bool { return scope[l.ID] }))
	})
	slices.SortFunc(result, func(a, b domain.Session) int {
		if n := date(b).Compare(date(a)); n != 0 {
			return n
		}
		return strings.Compare(a.ID, b.ID)
	})
	return result, nil
}

// DoubtSummary 描述 list_doubts 返回的疑惑条目及其引用的表达。
type DoubtSummary struct {
	SessionID    string             `json:"session_id" doc:"所属学习会话 Wiki ID"`
	SessionTitle string             `json:"session_title" doc:"所属学习会话标题"`
	Doubt        domain.Doubt       `json:"doubt" doc:"疑惑明细（保留原会话局部 ID）"`
	Expression   *domain.Expression `json:"expression,omitempty" doc:"doubt.ref 指向的对应用户表达（存在引用时返回）"`
}

func listDoubts(list []domain.Session, q query) (Page[DoubtSummary], error) {
	if q.Status == nil {
		q.Status = []string{"unresolved", "partial"}
	}
	var out []DoubtSummary
	for _, s := range list {
		for _, d := range s.Doubts {
			if !slices.Contains(q.Status, d.Status) {
				continue
			}
			row := DoubtSummary{s.ID, s.Title, d, nil}
			for _, e := range s.Expressions {
				if e.ID == d.Ref {
					row.Expression = &e
					break
				}
			}
			out = append(out, row)
		}
	}
	return paginate(out, q)
}
