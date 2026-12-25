package sqlite

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"learningwiki/internal/domain"
)

// SessionFilter 中检索词和命中概念取并集，再与来源、概念范围取交集。
type SessionFilter struct {
	Terms, Matches, Scope []string
	Source                domain.Source
	HasDoubts             bool
}

func (f SessionFilter) where() (string, []any) {
	const linked = "id IN (SELECT session_id FROM session_concepts WHERE concept_id IN (SELECT value FROM json_each(?)))"
	var where, alternatives []string
	var args []any
	for _, word := range f.Terms {
		// trigram 对少于三个字符的词没有索引项。
		if utf8.RuneCountInString(word) < 3 {
			alternatives = append(alternatives, "rowid IN (SELECT rowid FROM search WHERE instr(lower(content),?)>0)")
			args = append(args, word)
		} else {
			alternatives = append(alternatives, "rowid IN (SELECT rowid FROM search WHERE search MATCH ?)")
			args = append(args, `"`+strings.ReplaceAll(word, `"`, `""`)+`"`)
		}
	}
	if len(f.Matches) > 0 {
		ids, _ := json.Marshal(f.Matches)
		alternatives = append(alternatives, linked)
		args = append(args, string(ids))
	}
	if len(alternatives) > 0 {
		where = append(where, "("+strings.Join(alternatives, " OR ")+")")
	}
	for _, pair := range [][2]string{{"provider", f.Source.Provider}, {"session_id", f.Source.SessionID}, {"url", f.Source.URL}} {
		if pair[1] != "" {
			where = append(where, "json_extract(data,'$.source."+pair[0]+"')=?")
			args = append(args, pair[1])
		}
	}
	if len(f.Scope) > 0 {
		ids, _ := json.Marshal(f.Scope)
		where = append(where, linked)
		args = append(args, string(ids))
	}
	if f.HasDoubts {
		where = append(where, "json_array_length(data,'$.doubts')>0")
	}
	if len(where) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(where, " AND "), args
}

// Sessions 返回召回排序所需的全部候选。
func (t *Tx) Sessions(ctx context.Context, terms, concepts []string, src domain.Source) ([]domain.Session, error) {
	where, args := (SessionFilter{Terms: terms, Matches: concepts, Source: src}).where()
	return rowsOf[domain.Session](ctx, t, "SELECT data FROM sessions"+where, args...)
}

// SessionKey 是时间线排序键。保留真实时刻，避免按 RFC3339 文本比较不同时区或精度。
type SessionKey struct {
	ID string
	At time.Time
}

// SessionKeys 只读取候选的 ID 和有效学习时间，分页后再加载记录正文。
func (t *Tx) SessionKeys(ctx context.Context, f SessionFilter) ([]SessionKey, error) {
	where, args := f.where()
	rows, err := t.tx.QueryContext(ctx, `SELECT id, coalesce(json_extract(data,'$.started_at'), json_extract(data,'$.created_at')) FROM sessions`+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []SessionKey
	for rows.Next() {
		var key SessionKey
		var stamp string
		if err := rows.Scan(&key.ID, &stamp); err != nil {
			return nil, err
		}
		key.At, err = time.Parse(time.RFC3339, stamp)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

// SessionBatch 按给定顺序加载同一快照中的一批学习记录。
func (t *Tx) SessionBatch(ctx context.Context, keys []SessionKey) ([]domain.Session, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	ids := make([]string, len(keys))
	for i, k := range keys {
		ids[i] = k.ID
	}
	data, _ := json.Marshal(ids)
	return rowsOf[domain.Session](ctx, t, `SELECT s.data FROM json_each(?) k
		JOIN sessions s ON s.id=k.value ORDER BY k.key`, string(data))
}

// ConceptStats 按全部后代去重计算会话数；共现只统计与目标直接关联的同场概念。
func (t *Tx) ConceptStats(ctx context.Context, id string, scope []string) (int, map[string]int, error) {
	ids, _ := json.Marshal(scope)
	var total int
	if err := t.tx.QueryRowContext(ctx, `SELECT count(DISTINCT session_id) FROM session_concepts
		WHERE concept_id IN (SELECT value FROM json_each(?))`, string(ids)).Scan(&total); err != nil {
		return 0, nil, err
	}
	// (session_id, concept_id) 是主键，每对直接共现关系在同场只出现一次。
	rows, err := t.tx.QueryContext(ctx, `SELECT b.concept_id, count(*)
		FROM session_concepts a JOIN session_concepts b ON a.session_id=b.session_id
		WHERE a.concept_id=? AND b.concept_id<>a.concept_id GROUP BY b.concept_id`, id)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	counts := make(map[string]int)
	for rows.Next() {
		var key string
		var count int
		if err := rows.Scan(&key, &count); err != nil {
			return 0, nil, err
		}
		counts[key] = count
	}
	return total, counts, rows.Err()
}
