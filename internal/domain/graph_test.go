package domain

import (
	"errors"
	"reflect"
	"testing"
)

// docs/domain.md「联合创建与读取」：按整批最终关系校验，多父级允许共享祖先。
// 声明只用于创建或复用，不能借声明修改已存在的专题。
func TestGraphMergeDeclarations(t *testing.T) {
	graph, err := Graph{}.Merge([]Concept{
		{ID: "layout", Title: "内存布局", Level: "topic", Parents: []string{"rust", "memory"}},
		{ID: "rust", Title: "Rust", Level: "topic", Parents: []string{"cs"}},
		{ID: "memory", Title: "内存", Level: "topic", Parents: []string{"cs"}},
		{ID: "cs", Title: "计算机", Level: "domain"},
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	// 父级是集合，重排不产生变更，也不要求重传未修改的标题等字段。
	reused, err := graph.Merge([]Concept{{ID: "layout", Parents: []string{"memory", "rust"}}}, true)
	if err != nil || !reflect.DeepEqual(graph, reused) {
		t.Fatalf("重排父级应复用原专题，得到 %+v，错误 = %v", reused, err)
	}

	for _, tc := range []struct {
		name    string
		patch   Concept
		declare bool
		code    string
	}{
		{"声明不能覆盖标题", Concept{ID: "layout", Title: "新标题"}, true, "CONCEPT_CONFLICT"},
		{"同一父级不能重复关联", Concept{ID: "layout", Parents: []string{"rust", "rust"}}, false, "INVALID_INPUT"},
		{"父级必须存在", Concept{ID: "layout", Parents: []string{"missing"}}, false, "CONCEPT_NOT_FOUND"},
		{"不能归属于自身", Concept{ID: "layout", Parents: []string{"layout"}}, false, "CONCEPT_CYCLE"},
		{"根节点改挂到孙节点会形成间接环路", Concept{ID: "cs", Level: "topic", Parents: []string{"layout"}}, false, "CONCEPT_CYCLE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := graph.Merge([]Concept{tc.patch}, tc.declare)
			var p *Problem
			if !errors.As(err, &p) || p.Code != tc.code {
				t.Fatalf("期望 %s，得到 %v", tc.code, err)
			}
		})
	}
}
