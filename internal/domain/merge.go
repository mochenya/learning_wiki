package domain

import (
	"fmt"
	"net/url"
	"slices"
	"time"
)

func mergeItems[T comparable](field string, old, patch []T, key func(T) string, immutable bool) ([]T, error) {
	out := slices.Clone(old)
	index := make(map[string]int, len(old))
	for i, v := range old {
		index[key(v)] = i
	}
	seen := map[string]bool{}
	for i, v := range patch {
		id := key(v)
		path := fmt.Sprintf("%s[%d].id", field, i)
		if seen[id] {
			return nil, Invalid(path, "同一批次 ID 重复")
		}
		seen[id] = true
		pos, exists := index[id]
		if !exists {
			out = append(out, v)
			continue
		}
		if immutable && v != old[pos] {
			return nil, &Problem{"EXPRESSION_CONFLICT", path, "已有表达不能覆盖", "保留原判断，修正时用新 ID 追加 revision。"}
		}
		out[pos] = v
	}
	return out, nil
}

// Apply 将补丁合到副本，出错时应丢弃返回值，原记录保持不变。
// Schema 已拒绝 null 和空字符串。未传数组为 nil，显式 [] 仍参与替换规则。
func (s Session) Apply(p Session, graph Graph) (Session, error) {
	if p.Title != "" {
		s.Title = p.Title
	}
	if p.Started != "" {
		s.Started = p.Started
	}
	if p.Source.Provider != "" {
		s.Source = p.Source
	}
	if p.Recap != "" {
		s.Recap = p.Recap
	}
	if p.Covered != nil {
		s.Covered = p.Covered
	}
	if p.Focus != nil {
		s.Focus = p.Focus
	}
	if s.Title == "" {
		return s, Invalid("title", "新建需要标题")
	}
	if s.Recap == "" {
		return s, Invalid("recap", "新建需要概述")
	}
	if s.Source.Provider == "" {
		return s, Invalid("source", "新建需要来源")
	}
	if s.Source.URL != "" {
		u, err := url.Parse(s.Source.URL)
		if err != nil || u.Hostname() == "" {
			return s, Invalid("source.url", "需要有效的对话链接")
		}
	}
	if s.Started != "" {
		if _, err := time.Parse(time.RFC3339, s.Started); err != nil {
			return s, Invalid("started_at", "使用带时区的 RFC3339 时间")
		}
	}
	if s.Covered == nil {
		return s, Invalid("ai_covered_range", "需要 AI 讲解范围")
	}
	if s.Focus == nil {
		return s, Invalid("user_focus_range", "需要用户关注范围")
	}
	if s.ID == "" {
		if p.Expressions == nil {
			return s, Invalid("user_expressions", "无表达时传 []")
		}
		if p.Doubts == nil {
			return s, Invalid("doubts", "无疑惑时传 []")
		}
		s.Expressions = []Expression{}
		s.Doubts = []Doubt{}
	}
	var err error
	s.Expressions, err = mergeItems("user_expressions", s.Expressions, p.Expressions, func(v Expression) string { return v.ID }, true)
	if err != nil {
		return s, err
	}
	s.Doubts, err = mergeItems("doubts", s.Doubts, p.Doubts, func(v Doubt) string { return v.ID }, false)
	if err != nil {
		return s, err
	}
	for i, v := range p.Doubts {
		if v.Ref != "" && !slices.ContainsFunc(s.Expressions, func(e Expression) bool { return e.ID == v.Ref }) {
			return s, &Problem{"INVALID_REFERENCE", fmt.Sprintf("doubts[%d].ref", i), "本场没有对应表达", "引用本场已有或同次新增的表达 ID。"}
		}
	}
	s.Links, err = mergeItems("concepts", s.Links, p.Links, func(v Link) string { return v.ID }, false)
	if err != nil {
		return s, err
	}
	if len(s.Links) == 0 {
		return s, Invalid("concepts", "至少关联一个概念")
	}
	for i, v := range p.Links {
		if _, ok := graph[v.ID]; !ok {
			return s, Missing(fmt.Sprintf("concepts[%d].id", i), v.ID)
		}
	}
	return s, nil
}
