package app

import (
	"context"
	"encoding/json"
	"testing"
)

// 模拟远端返回的通用 JSON，包括翻页时新写入概念导致的重复节点。
type catalogCaller struct {
	t      *testing.T
	calls  int
	repeat bool
}

func (c *catalogCaller) Call(_ context.Context, name string, raw json.RawMessage, dry bool) (any, error) {
	c.t.Helper()
	c.calls++
	var params map[string]any
	if err := json.Unmarshal(raw, &params); err != nil {
		c.t.Fatal(err)
	}
	if name != "find_concepts" || dry || params["limit"] != float64(100) {
		c.t.Fatalf("意外请求 %s %s", name, raw)
	}
	switch c.calls {
	case 1:
		if len(params) != 1 {
			c.t.Fatalf("应省略零值字段 %s", raw)
		}
		return map[string]any{"items": []any{map[string]any{"id": "a"}}, "next_cursor": "more"}, nil
	case 2:
		if len(params) != 2 || params["cursor"] != "more" {
			c.t.Fatalf("应原样续传游标 %s", raw)
		}
		page := map[string]any{"items": []any{map[string]any{"id": "a"}, map[string]any{"id": "b", "parent_ids": []string{"a"}}}}
		if c.repeat {
			page["next_cursor"] = "more"
		}
		return page, nil
	default:
		c.t.Fatal("不应继续翻页")
		return nil, nil
	}
}

func TestConceptTreeContract(t *testing.T) {
	rows, err := ConceptTree(t.Context(), &catalogCaller{t: t})
	if err != nil || len(rows) != 2 || rows[0].ID != "a" || rows[1].ID != "b" || len(rows[1].Parents) != 1 || rows[1].Parents[0] != "a" {
		t.Fatalf("目录 %v，错误 %v", rows, err)
	}
	if _, err := ConceptTree(t.Context(), &catalogCaller{t: t, repeat: true}); err == nil {
		t.Fatal("应拒绝重复的远程游标")
	}
}
