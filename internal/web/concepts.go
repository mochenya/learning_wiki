package web

import (
	"context"
	"strings"

	"learningwiki/internal/app"
)

type listConceptsInput struct {
	Query    string `query:"query" doc:"按 ID、标题或别名匹配"`
	ParentID string `query:"parent_id" doc:"仅列指定父级的直接子概念"`
	Level    string `query:"level" enum:"domain,topic" doc:"概念层级（domain 或 topic）"`
	Limit    int    `query:"limit" minimum:"1" maximum:"100" doc:"每页条数（默认 20，上限 100）"`
	Cursor   string `query:"cursor" doc:"上一页返回的 next_cursor"`
}

// ConceptTreeBody 包装聚合后的去重概念目录。
type ConceptTreeBody struct {
	Items []app.ConceptSummary `json:"items" doc:"去重概念节点列表，前端按 parent_ids 构建多父级树"`
}

type conceptIDInput struct {
	ID string `path:"id" minLength:"1" doc:"概念稳定 slug ID"`
}

type upsertConceptInput struct {
	RawBody []byte         // 配合 Body 保留原始字节且不覆盖 op.RequestBody 自定义 Schema
	Body    map[string]any // 仅用于声明 application/json 内容类型，实际校验由 app.Service 执行
}

func (h *Handler) opListConcepts(ctx context.Context, input *listConceptsInput) (*bodyOutput[app.Page[app.ConceptSummary]], error) {
	page, err := app.Query[app.Page[app.ConceptSummary]](ctx, h.opts.Caller, "find_concepts", app.QueryInput{
		Query: strings.TrimSpace(input.Query), Parent: strings.TrimSpace(input.ParentID),
		Level: strings.TrimSpace(input.Level), Limit: input.Limit, Cursor: strings.TrimSpace(input.Cursor),
	})
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &bodyOutput[app.Page[app.ConceptSummary]]{Body: page}, nil
}

func (h *Handler) opConceptTree(ctx context.Context, _ *struct{}) (*bodyOutput[ConceptTreeBody], error) {
	rows, err := app.ConceptTree(ctx, h.opts.Caller)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &bodyOutput[ConceptTreeBody]{Body: ConceptTreeBody{Items: rows}}, nil
}

func (h *Handler) opGetConcept(ctx context.Context, input *conceptIDInput) (*bodyOutput[app.ConceptDetail], error) {
	typed, err := app.Query[app.ConceptDetail](ctx, h.opts.Caller, "get_concept", app.QueryInput{ID: strings.TrimSpace(input.ID)})
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &bodyOutput[app.ConceptDetail]{Body: typed}, nil
}

func (h *Handler) opUpsertConcept(ctx context.Context, input *upsertConceptInput) (*bodyOutput[app.ConceptBatchResult], error) {
	raw, err := validateRawJSONObject(input.RawBody)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	typed, err := app.CallAs[app.ConceptBatchResult](ctx, h.opts.Caller, "upsert_concept", raw, false)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &bodyOutput[app.ConceptBatchResult]{Body: typed}, nil
}
