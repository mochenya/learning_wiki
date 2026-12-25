// Package app 为 CLI、MCP 和 Web 提供一致的输入校验和业务用例。
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"learningwiki/docs"
	"learningwiki/internal/domain"
	"learningwiki/internal/sqlite"
)

// Tool 说明调用入口可公开的契约和写入能力。
type Tool struct {
	Name, Description string
	Schema            json.RawMessage
	Write             bool
	validator         *jsonschema.Resolved
}

// Service 在一次调用中共享同一个数据库快照。
type Service struct {
	store *sqlite.Store
	tools map[string]Tool
}

// New 在启动时解析并检查全部工具契约。
func New(db *sqlite.Store) (*Service, error) {
	s := &Service{store: db, tools: map[string]Tool{}}
	for _, name := range []string{"upsert_concept", "upsert_session"} {
		schema, err := docs.Schemas.ReadFile(strings.ReplaceAll(name, "_", "-") + ".schema.json")
		if err != nil {
			return nil, err
		}
		if err = s.add(Tool{Name: name, Schema: schema, Write: true}); err != nil {
			return nil, err
		}
	}
	for _, q := range reads {
		if err := s.add(Tool{Name: q.name, Description: q.desc, Schema: querySchema(q.name, q.fields)}); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Service) add(t Tool) error {
	var schema jsonschema.Schema
	if err := json.Unmarshal(t.Schema, &schema); err != nil {
		return err
	}
	if t.Description == "" {
		t.Description = schema.Description
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return fmt.Errorf("%s: %w", t.Name, err)
	}
	t.validator = resolved
	s.tools[t.Name] = t
	return nil
}

// Tools 按固定顺序列出协议工具，不包含本地管理命令。
func (s *Service) Tools() []Tool {
	result := []Tool{}
	for _, q := range reads {
		result = append(result, s.tools[q.name])
	}
	return append(result, s.tools["upsert_concept"], s.tools["upsert_session"])
}

// Call 校验原始参数后执行单个用例。预览只允许用于本地会话写入，始终回滚。
func (s *Service) Call(ctx context.Context, name string, raw json.RawMessage, dry bool) (any, error) {
	t, ok := s.tools[name]
	if !ok {
		return nil, domain.Invalid("tool", "未知工具")
	}
	if dry && name != "upsert_session" {
		return nil, domain.Invalid("dry_run", "仅支持会话预览")
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return nil, domain.Invalid("input", "请输入单个 JSON 对象")
	}
	if err := t.validator.Validate(obj); err != nil {
		// 直接检查参数值定位越界字段，不依赖 Schema 库的报错文案。
		if limit, ok := obj["limit"].(float64); ok && !t.Write && (limit < 1 || limit > float64(maxLimit(name))) {
			return nil, domain.Invalid("limit", fmt.Sprintf("请提供 1 至 %d 之间的整数", maxLimit(name)))
		}
		return nil, domain.Invalid("input", err.Error())
	}
	var out any
	err := s.store.Transact(ctx, !t.Write, dry, func(tx *sqlite.Tx) error {
		var err error
		now := time.Now().UTC().Format(time.RFC3339Nano)
		switch name {
		case "upsert_concept":
			var in struct {
				Concepts []domain.Concept `json:"concepts"`
			}
			if err = json.Unmarshal(raw, &in); err != nil {
				return err
			}
			var results []ChangeResult
			_, results, err = saveConcepts(ctx, tx, in.Concepts, false, now)
			out = ConceptBatchResult{Results: results}
		case "upsert_session":
			var in sessionInput
			if err = json.Unmarshal(raw, &in); err != nil {
				return err
			}
			if len(obj) == 1 && in.ID != "" {
				return domain.Invalid("id", "补丁缺少要修改的字段")
			}
			out, err = saveSession(ctx, tx, in, dry, now)
		default:
			var q QueryInput
			if err = json.Unmarshal(raw, &q); err != nil {
				return domain.Invalid("input", err.Error())
			}
			out, err = read(ctx, tx, name, q)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
