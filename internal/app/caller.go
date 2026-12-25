package app

import (
	"context"
	"encoding/json"
	"errors"
)

// Caller 由本地 Service 和远程 MCP 客户端实现。两种入口共用工具名和 JSON 契约。
type Caller interface {
	// Call 返回结构化结果。dry 为真时不得持久化任何变更。
	Call(ctx context.Context, name string, args json.RawMessage, dry bool) (any, error)
}

// CallAs 保留写入补丁的原始字节，直接复用本地结果，仅对远程的通用 JSON 做类型转换。
func CallAs[T any](ctx context.Context, c Caller, name string, raw json.RawMessage, dry bool) (T, error) {
	var result T
	v, err := c.Call(ctx, name, raw, dry)
	if err != nil {
		return result, err
	}
	if value, ok := v.(T); ok {
		return value, nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return result, err
	}
	err = json.Unmarshal(data, &result)
	return result, err
}

// Query 按工具契约序列化查询，省略未提供的筛选条件。
func Query[T any](ctx context.Context, c Caller, name string, in QueryInput) (T, error) {
	raw, err := json.Marshal(in)
	if err != nil {
		var zero T
		return zero, err
	}
	return CallAs[T](ctx, c, name, raw, false)
}

// ConceptTree 逐页收集概念节点，供 CLI 与 Web 按各自的展示方式展开多父级关系。
func ConceptTree(ctx context.Context, c Caller) ([]ConceptSummary, error) {
	rows := []ConceptSummary{}
	in := QueryInput{Limit: maxLimit("find_concepts")}
	cursors := map[string]bool{}
	seen := map[string]bool{}
	for {
		page, err := Query[Page[ConceptSummary]](ctx, c, "find_concepts", in)
		if err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			if !seen[item.ID] {
				rows = append(rows, item)
				seen[item.ID] = true
			}
		}
		if page.NextCursor == "" {
			return rows, nil
		}
		if cursors[page.NextCursor] {
			return nil, errors.New("概念目录返回了重复的分页游标")
		}
		cursors[page.NextCursor] = true
		in.Cursor = page.NextCursor
	}
}
