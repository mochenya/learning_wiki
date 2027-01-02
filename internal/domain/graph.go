package domain

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
)

const (
	visitVisiting = 1
	visitDone     = 2
)

func unique(values []string) []string {
	result := []string{}
	for _, v := range values {
		if !slices.Contains(result, v) {
			result = append(result, v)
		}
	}
	return result
}

func sameSet(a, b []string) bool {
	return len(a) == len(b) && slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// Merge 在副本上校验整批变更。声明模式只能创建或复用一致的概念。
func (g Graph) Merge(patches []Concept, declarations bool) (Graph, error) {
	next := maps.Clone(g)
	field := "concepts"
	if declarations {
		field = "new_concepts"
	}
	seen := map[string]bool{}
	for i, p := range patches {
		path := fmt.Sprintf("%s[%d]", field, i)
		if seen[p.ID] {
			return nil, Invalid(path+".id", "同一批次 ID 重复")
		}
		seen[p.ID] = true
		old, exists := g[p.ID]
		c := old
		if !exists {
			c = Concept{ID: p.ID, Parents: []string{}, Aliases: []string{}}
		}
		if p.Title != "" {
			c.Title = p.Title
		}
		if p.Level != "" {
			c.Level = p.Level
		}
		if p.Summary != "" {
			c.Summary = p.Summary
		}
		if p.Body != "" {
			c.Body = p.Body
		}
		if p.Aliases != nil {
			a := unique(p.Aliases)
			// 集合未变时保留原有顺序，避免外层 reflect.DeepEqual 因仅调整顺序而误判更新、刷新 updated_at 或触发声明冲突。
			if !sameSet(c.Aliases, a) {
				c.Aliases = a
			}
		}
		if p.Parents != nil {
			if len(unique(p.Parents)) != len(p.Parents) {
				return nil, Invalid(path+".parent_ids", "重复父级")
			}
			// 父级按集合语义比对，集合未变时保留原有顺序，避免外层 reflect.DeepEqual 因仅调整顺序而误判更新、刷新 updated_at 或触发声明冲突。
			if !sameSet(c.Parents, p.Parents) {
				c.Parents = p.Parents
			}
		}
		if declarations && exists && !reflect.DeepEqual(old, c) {
			return nil, &Problem{"CONCEPT_CONFLICT", path, "声明与已有概念冲突", "复用已有 ID，修改专题请用 upsert_concept。"}
		}
		if c.Title == "" || c.Level == "" {
			return nil, Invalid(path, "新概念需要 title 和 level")
		}
		if (c.Level == "domain") != (len(c.Parents) == 0) {
			return nil, Invalid(path+".parent_ids", "domain 无父级，topic 至少有一个父级")
		}
		next[p.ID] = c
	}
	// 同批子级可能出现在父级之前，必须先组装最终图。
	state := map[string]int{}
	var visit func(string, string) error
	visit = func(id, path string) error {
		if state[id] == visitVisiting {
			return &Problem{"CONCEPT_CYCLE", path, "概念层级形成环路", "移除指向自身或后代的父级。"}
		}
		if state[id] == visitDone {
			return nil
		}
		c, ok := next[id]
		if !ok {
			return Missing(path, id)
		}
		state[id] = visitVisiting
		for _, parent := range c.Parents {
			if err := visit(parent, path); err != nil {
				return err
			}
		}
		state[id] = visitDone
		return nil
	}
	for i, p := range patches {
		if err := visit(p.ID, fmt.Sprintf("%s[%d].parent_ids", field, i)); err != nil {
			return nil, err
		}
	}
	return next, nil
}
