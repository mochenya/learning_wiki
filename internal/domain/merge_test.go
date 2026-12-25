package domain

import (
	"errors"
	"reflect"
	"testing"
)

// docs/domain.md「Session 局部更新」：表达保存当时的判断，疑惑记录当前状态。
// 同一条疑惑可以重现，但不能把最初的误判改写成后来修正的观点。
func TestSessionApplyHistory(t *testing.T) {
	graph := Graph{"rust": {ID: "rust", Title: "Rust", Level: "domain"}}
	first := Expression{ID: "e1", Kind: "prediction", Statement: "我猜借用会转移所有权。"}
	revision := Expression{ID: "e2", Kind: "revision", Statement: "我改认为借用不会转移所有权。"}
	old := Session{ID: "s1", Title: "借用", Source: Source{Provider: "codex"}, Recap: "讨论借用与所有权。",
		Covered: []string{"借用", "移动"}, Focus: []string{"借用是否转移所有权"},
		Expressions: []Expression{first}, Links: []Link{{ID: "rust"}},
		Doubts: []Doubt{{ID: "d1", Point: "借用会转移所有权吗？", Status: "resolved", Ref: "e1"}}}

	t.Run("整组替换关注范围，按 ID 合并的空数组保留历史", func(t *testing.T) {
		patch := Session{Focus: []string{"可变借用"}, Expressions: []Expression{}, Doubts: []Doubt{}, Links: []Link{}}
		want := old
		want.Focus = patch.Focus
		got, err := old.Apply(patch, graph)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("合并结果 = %+v，错误 = %v", got, err)
		}
	})
	t.Run("修正另起 ID，同批重开的疑惑可引用新表达，重放不重复追加", func(t *testing.T) {
		reopened := Doubt{ID: "d1", Point: "可变借用也一样吗？", Status: "partial", Ref: "e2"}
		patch := Session{Expressions: []Expression{revision}, Doubts: []Doubt{reopened}}
		want := old
		want.Expressions = []Expression{first, revision}
		want.Doubts = []Doubt{reopened}
		got := old
		for i := 1; i <= 2; i++ {
			next, err := got.Apply(patch, graph)
			if err != nil || !reflect.DeepEqual(next, want) {
				t.Fatalf("第 %d 次合并 = %+v，错误 = %v", i, next, err)
			}
			got = next
		}
		if old.Doubts[0].Status != "resolved" {
			t.Fatal("合并修改了原记录")
		}
	})
	t.Run("同 ID 改写旧表达必须拒绝", func(t *testing.T) {
		changed := revision
		changed.ID = first.ID
		_, err := old.Apply(Session{Expressions: []Expression{changed}}, graph)
		var problem *Problem
		if !errors.As(err, &problem) || problem.Code != "EXPRESSION_CONFLICT" || old.Expressions[0] != first {
			t.Fatalf("原表达 = %+v，错误 = %v", old.Expressions, err)
		}
	})
}

// 覆盖空白、Unicode 和任意陈述内容，检查合并过程不改变旧判断。
func FuzzExpressionHistory(f *testing.F) {
	f.Add("我猜会转移所有权。", "我改认为只是借用。")
	f.Add("同一句话", "同一句话")
	f.Fuzz(func(t *testing.T, before, after string) {
		first := Expression{ID: "e1", Kind: "prediction", Statement: before}
		original := Session{
			ID: "s1", Title: "借用", Source: Source{Provider: "codex"}, Recap: "讨论借用",
			Covered: []string{}, Focus: []string{}, Expressions: []Expression{first}, Doubts: []Doubt{},
			Links: []Link{{ID: "rust"}},
		}
		graph := Graph{"rust": {ID: "rust"}}
		patch := Session{Expressions: []Expression{{ID: "e2", Kind: "revision", Statement: after}}}
		next, err := original.Apply(patch, graph)
		if err != nil || len(next.Expressions) != 2 || next.Expressions[0] != first || next.Expressions[1] != patch.Expressions[0] {
			t.Fatalf("追加修正失败 %v", err)
		}
		replayed, err := next.Apply(patch, graph)
		if err != nil || !reflect.DeepEqual(next, replayed) || len(original.Expressions) != 1 || original.Expressions[0] != first {
			t.Fatalf("补丁重放改变历史 %v", err)
		}
	})
}
