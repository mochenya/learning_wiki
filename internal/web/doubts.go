package web

import (
	"context"
	"encoding/json"
	"strings"

	"learningwiki/internal/app"
)

// ListDoubtsInput 定义 GET /api/v1/doubts 的过滤与分页参数。
type ListDoubtsInput struct {
	ConceptID string   `query:"concept_id" doc:"按概念及其后代过滤"`
	Status    []string `query:"status,explode" enum:"unresolved,partial,resolved,unknown" doc:"疑惑状态（可重复传参，如 unresolved、partial、resolved、unknown）"`
	Limit     int      `query:"limit" minimum:"1" maximum:"100" doc:"每页条数（默认 20，上限 100）"`
	Cursor    string   `query:"cursor" doc:"上一页返回的 next_cursor"`
}

// ListDoubtsOutput 包装疑惑分页列表响应。
type ListDoubtsOutput struct {
	Body app.Page[app.DoubtSummary]
}

func (h *Handler) opListDoubts(ctx context.Context, input *ListDoubtsInput) (*ListDoubtsOutput, error) {
	params := map[string]any{}
	if v := strings.TrimSpace(input.ConceptID); v != "" {
		params["concept_id"] = v
	}
	if v := strings.TrimSpace(input.Cursor); v != "" {
		params["cursor"] = v
	}
	if input.Limit > 0 {
		params["limit"] = input.Limit
	}
	var statuses []string
	for _, s := range input.Status {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			statuses = append(statuses, trimmed)
		}
	}
	if len(statuses) > 0 {
		params["status"] = statuses
	}
	raw, _ := json.Marshal(params)
	out, err := h.opts.Caller.Call(ctx, "list_doubts", raw, false)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	typed, err := decodeAs[app.Page[app.DoubtSummary]](out)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &ListDoubtsOutput{Body: typed}, nil
}
