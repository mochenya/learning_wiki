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

// DoubtSummary 描述 list_doubts 返回的疑惑条目及其引用的表达。
type DoubtSummary struct {
	SessionID    string             `json:"session_id" doc:"所属学习会话 Wiki ID"`
	SessionTitle string             `json:"session_title" doc:"所属学习会话标题"`
	Doubt        domain.Doubt       `json:"doubt" doc:"疑惑明细（保留原会话局部 ID）"`
	Expression   *domain.Expression `json:"expression,omitempty" doc:"doubt.ref 指向的对应用户表达（存在引用时返回）"`
}

// 游标保留上页末条的排序键。疑惑另存下一项的原始下标，以便在同一场内续读。
type timelineCursor struct {
	ID        string     `json:"id"`
	At        *time.Time `json:"at"`
	NextDoubt int        `json:"d,omitempty"`
}

func (c timelineCursor) encode() (string, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func parseCursor(raw string, doubts bool) (timelineCursor, int, error) {
	var cursor timelineCursor
	if raw == "" {
		return cursor, 0, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err == nil {
		// 兼容 0.1.x 的数字偏移量，后续页统一返回排序键。
		if offset, err := strconv.Atoi(string(data)); err == nil && offset >= 0 {
			return cursor, offset, nil
		}
		if json.Unmarshal(data, &cursor) == nil && cursor.ID != "" && cursor.At != nil && cursor.NextDoubt >= 0 && (cursor.NextDoubt > 0) == doubts {
			return cursor, 0, nil
		}
	}
	return timelineCursor{}, 0, domain.Invalid("cursor", "请沿用上一页的 next_cursor")
}

// 时间以 RFC3339 的真实时刻比较，包括时区与纳秒精度，不依赖存储字符串的字典序。
func timelineKeys(ctx context.Context, tx *sqlite.Tx, q QueryInput, g domain.Graph, filter sqlite.SessionFilter, cursor timelineCursor) ([]sqlite.SessionKey, error) {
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
		if err != nil || (q.From != "" && !from.Before(to)) {
			return nil, domain.Invalid("to", "需要晚于起点的 RFC3339 时间")
		}
	}
	if q.Concept != "" {
		filter.Scope = descendants(g, q.Concept)
	}
	keys, err := tx.SessionKeys(ctx, filter)
	if err != nil {
		return nil, err
	}
	keys = slices.DeleteFunc(keys, func(k sqlite.SessionKey) bool {
		if (q.From != "" && k.At.Before(from)) || (q.To != "" && !k.At.Before(to)) {
			return true
		}
		if cursor.ID == "" {
			return false
		}
		if n := k.At.Compare(*cursor.At); n != 0 {
			return n > 0
		}
		return k.ID < cursor.ID || (k.ID == cursor.ID && cursor.NextDoubt == 0)
	})
	slices.SortFunc(keys, func(a, b sqlite.SessionKey) int {
		if n := b.At.Compare(a.At); n != 0 {
			return n
		}
		return strings.Compare(a.ID, b.ID)
	})
	return keys, nil
}

func listSessions(ctx context.Context, tx *sqlite.Tx, q QueryInput, terms []string, g domain.Graph) (Page[SessionSummary], error) {
	page := Page[SessionSummary]{}
	cursor, offset, err := parseCursor(q.Cursor, false)
	if err != nil {
		return page, err
	}
	filter := sqlite.SessionFilter{Terms: terms, Source: q.Source}
	if len(terms) > 0 {
		filter.Matches = conceptIDs(matchConcepts(g, q, terms))
	}
	keys, err := timelineKeys(ctx, tx, q, g, filter, cursor)
	if err != nil {
		return page, err
	}
	keys = keys[min(offset, len(keys)):]
	if len(keys) > q.Limit {
		keys = keys[:q.Limit]
		last := keys[len(keys)-1]
		page.NextCursor, err = timelineCursor{ID: last.ID, At: &last.At}.encode()
		if err != nil {
			return page, err
		}
	}
	items, err := tx.SessionBatch(ctx, keys)
	if err != nil {
		return page, err
	}
	page.Items = summaries(items, terms)
	return page, nil
}

func listDoubts(ctx context.Context, tx *sqlite.Tx, q QueryInput, g domain.Graph) (Page[DoubtSummary], error) {
	page := Page[DoubtSummary]{Items: []DoubtSummary{}}
	cursor, skip, err := parseCursor(q.Cursor, true)
	if err != nil {
		return page, err
	}
	keys, err := timelineKeys(ctx, tx, q, g, sqlite.SessionFilter{HasDoubts: true}, cursor)
	if err != nil {
		return page, err
	}
	if q.Status == nil {
		q.Status = []string{"unresolved", "partial"}
	}
	// 状态过滤后每场命中数不定，按批加载，找到下一条有效疑惑才签发游标。
	var last timelineCursor
	for batch := range slices.Chunk(keys, 64) {
		items, err := tx.SessionBatch(ctx, batch)
		if err != nil {
			return page, err
		}
		for i, s := range items {
			for j, d := range s.Doubts {
				if (s.ID == cursor.ID && j < cursor.NextDoubt) || !slices.Contains(q.Status, d.Status) {
					continue
				}
				if skip > 0 {
					skip--
					continue
				}
				if len(page.Items) == q.Limit {
					page.NextCursor, err = last.encode()
					return page, err
				}
				row := DoubtSummary{SessionID: s.ID, SessionTitle: s.Title, Doubt: d}
				for _, e := range s.Expressions {
					if e.ID == d.Ref {
						row.Expression = &e
						break
					}
				}
				page.Items = append(page.Items, row)
				last = timelineCursor{ID: s.ID, At: &batch[i].At, NextDoubt: j + 1}
			}
		}
	}
	return page, nil
}
