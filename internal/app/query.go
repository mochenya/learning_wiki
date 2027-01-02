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

// QueryInput 是各只读工具的参数全集，各工具可接受的字段由 reads 限定。
type QueryInput struct {
	ID      string        `json:"id,omitempty"`
	Query   string        `json:"query,omitempty"`
	Level   string        `json:"level,omitempty"`
	From    string        `json:"from,omitempty"`
	To      string        `json:"to,omitempty"`
	Cursor  string        `json:"cursor,omitempty"`
	Concept string        `json:"concept_id,omitempty"`
	Parent  string        `json:"parent_id,omitempty"`
	Source  domain.Source `json:"source,omitzero"`
	Status  []string      `json:"status,omitempty"`
	Limit   int           `json:"limit,omitempty"`
}

// Page 表示游标分页响应。
type Page[T any] struct {
	Items      []T    `json:"items" doc:"当前页数据列表"`
	NextCursor string `json:"next_cursor,omitempty" doc:"下一页不透明游标，末页时省略"`
}

func paginate[T any](all []T, q QueryInput) (Page[T], error) {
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
	end := min(offset+q.Limit, len(all))
	p.Items = all[offset:end]
	if end < len(all) {
		p.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(end)))
	}
	return p, nil
}

func read(ctx context.Context, tx *sqlite.Tx, name string, q QueryInput) (any, error) {
	if name == "get_session" {
		return tx.Session(ctx, q.ID)
	}
	terms := strings.Fields(strings.ToLower(q.Query))
	if len(terms) > 32 || ((name == "get_context" || q.Query != "") && len(terms) == 0) {
		return nil, domain.Invalid("query", "请提供 1 至 32 个检索词")
	}
	if q.Limit == 0 && name != "get_context" {
		q.Limit = 20
	}
	switch name {
	case "find_concepts":
		graph, err := tx.Graph(ctx)
		if err != nil {
			return nil, err
		}
		return paginate(matchConcepts(graph, q, terms), q)
	case "get_concept":
		graph, err := tx.Graph(ctx)
		if err != nil {
			return nil, err
		}
		return conceptDetail(ctx, tx, graph, q.ID)
	case "get_context":
		graph, err := tx.Graph(ctx)
		if err != nil {
			return nil, err
		}
		return getContext(ctx, tx, q, terms, graph)
	case "list_sessions":
		var graph domain.Graph
		if q.Concept != "" || len(terms) > 0 {
			var err error
			if graph, err = tx.Graph(ctx); err != nil {
				return nil, err
			}
		}
		return listSessions(ctx, tx, q, terms, graph)
	case "list_doubts":
		var graph domain.Graph
		if q.Concept != "" {
			var err error
			if graph, err = tx.Graph(ctx); err != nil {
				return nil, err
			}
		}
		return listDoubts(ctx, tx, q, graph)
	default:
		return nil, domain.Invalid("tool", "未知查询")
	}
}

func conceptIDs(concepts []ConceptSummary) []string {
	ids := make([]string, len(concepts))
	for i, c := range concepts {
		ids[i] = c.ID
	}
	return ids
}

func descendants(g domain.Graph, id string) []string {
	included := map[string]bool{id: true}
	children := map[string][]string{}
	for _, c := range g {
		for _, p := range c.Parents {
			children[p] = append(children[p], c.ID)
		}
	}
	queue := []string{id}
	for i := 0; i < len(queue); i++ {
		for _, child := range children[queue[i]] {
			if !included[child] {
				included[child] = true
				queue = append(queue, child)
			}
		}
	}
	return queue
}

func date(s domain.Session) time.Time {
	v := s.Started
	if v == "" {
		v = s.Created
	}
	t, _ := time.Parse(time.RFC3339, v)
	return t
}

func sortTimeline(sessions []domain.Session) {
	slices.SortFunc(sessions, func(a, b domain.Session) int {
		if n := date(b).Compare(date(a)); n != 0 {
			return n
		}
		return strings.Compare(a.ID, b.ID)
	})
}
