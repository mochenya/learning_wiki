package web

import (
	"context"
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
	var statuses []string
	for _, s := range input.Status {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			statuses = append(statuses, trimmed)
		}
	}
	typed, err := app.Query[app.Page[app.DoubtSummary]](ctx, h.opts.Caller, "list_doubts", app.QueryInput{
		Concept: strings.TrimSpace(input.ConceptID), Status: statuses,
		Limit: input.Limit, Cursor: strings.TrimSpace(input.Cursor),
	})
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &ListDoubtsOutput{Body: typed}, nil
}
