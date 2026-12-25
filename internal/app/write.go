package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"slices"

	"learningwiki/internal/domain"
	"learningwiki/internal/sqlite"
)

type sessionInput struct {
	domain.Session
	New []domain.Concept `json:"new_concepts"`
}

// ChangeResult 描述单条概念或会话写入的执行结果。
type ChangeResult struct {
	ID     string `json:"id,omitempty" doc:"目标记录稳定 ID"`
	Action string `json:"action" enum:"created,updated,unchanged" doc:"实际执行结果：created、updated 或 unchanged"`
}

// ConceptBatchResult 描述 upsert_concept 批次写入结果。
type ConceptBatchResult struct {
	Results []ChangeResult `json:"results" doc:"按请求顺序返回的每条概念处理结果"`
}

// SessionResult 描述 upsert_session 写入或预览结果。
type SessionResult struct {
	ChangeResult
	Created []string `json:"created_concepts,omitempty" doc:"本次联合创建实际新建的概念 ID 列表"`
	Preview bool     `json:"dry_run,omitempty" doc:"为 true 表示仅回滚预览，未持久落库"`
	Fields  []string `json:"changed_fields,omitempty" doc:"dry_run 预览时发生变化的字段路径列表"`
}

func saveConcepts(ctx context.Context, tx *sqlite.Tx, items []domain.Concept, declare bool, now string) (domain.Graph, []ChangeResult, error) {
	old, err := tx.Graph(ctx)
	if err != nil {
		return nil, nil, err
	}
	if len(items) == 0 {
		return old, nil, nil
	}
	next, err := old.Merge(items, declare)
	if err != nil {
		return nil, nil, err
	}
	var results []ChangeResult
	for _, p := range items {
		c := next[p.ID]
		prev, exists := old[c.ID]
		action := "unchanged"
		if !reflect.DeepEqual(prev, c) {
			action = "updated"
			if !exists {
				action = "created"
				c.Created = now
			}
			c.Updated = now
			if err = tx.SaveConcept(ctx, c); err != nil {
				return nil, nil, err
			}
		}
		results = append(results, ChangeResult{c.ID, action})
	}
	return next, results, nil
}

func saveSession(ctx context.Context, tx *sqlite.Tx, in sessionInput, dry bool, now string) (SessionResult, error) {
	r := SessionResult{Preview: dry}
	var old domain.Session
	var err error
	if in.ID != "" {
		old, err = tx.Session(ctx, in.ID)
		if err != nil {
			return r, err
		}
	}
	graph, changes, err := saveConcepts(ctx, tx, in.New, true, now)
	if err != nil {
		return r, err
	}
	for _, c := range changes {
		if c.Action == "created" {
			r.Created = append(r.Created, c.ID)
		}
	}
	next, err := old.Apply(in.Session, graph)
	if err != nil {
		return r, err
	}
	r.ID = old.ID
	if dry {
		r.Fields, err = changedFields(old, next)
		if err != nil {
			return r, err
		}
	}
	if reflect.DeepEqual(old, next) {
		r.Action = "unchanged"
		return r, nil
	}
	r.Action = "updated"
	if in.ID == "" {
		var buf [12]byte
		rand.Read(buf[:])
		next.ID = "s-" + hex.EncodeToString(buf[:])
		if !dry {
			r.ID = next.ID
		}
		next.Created = now
		r.Action = "created"
	}
	next.Updated = now
	return r, tx.SaveSession(ctx, next)
}

func changedFields(before, after domain.Session) ([]string, error) {
	// 按输出字段比较，使用 JSON 标签中的名称，并覆盖 omitempty 导致的字段消失。
	fields := func(s domain.Session) (map[string]json.RawMessage, error) {
		raw, err := json.Marshal(s)
		if err != nil {
			return nil, err
		}
		var obj map[string]json.RawMessage
		err = json.Unmarshal(raw, &obj)
		return obj, err
	}
	old, err := fields(before)
	if err != nil {
		return nil, err
	}
	next, err := fields(after)
	if err != nil {
		return nil, err
	}
	var changes []string
	for k, v := range next {
		if !bytes.Equal(old[k], v) {
			changes = append(changes, k)
		}
		delete(old, k)
	}
	for k := range old {
		changes = append(changes, k)
	}
	slices.Sort(changes)
	return changes, nil
}
