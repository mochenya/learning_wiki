package web

import (
	"context"
	"strings"

	"learningwiki/internal/app"
)

// ListConceptsInput 定义 GET /api/v1/concepts 的过滤与分页参数。
type ListConceptsInput struct {
	Query    string `query:"query" doc:"按 ID、标题或别名匹配"`
	ParentID string `query:"parent_id" doc:"仅列指定父级的直接子概念"`
	Level    string `query:"level" enum:"domain,topic" doc:"概念层级（domain 或 topic）"`
	Limit    int    `query:"limit" minimum:"1" maximum:"100" doc:"每页条数（默认 20，上限 100）"`
	Cursor   string `query:"cursor" doc:"上一页返回的 next_cursor"`
}

// ListConceptsOutput 包装概念分页列表响应。
type ListConceptsOutput struct {
	Body app.Page[app.ConceptSummary]
}

// ConceptTreeBody 包装聚合后的去重概念目录。
type ConceptTreeBody struct {
	Items []app.ConceptSummary `json:"items" doc:"去重概念节点列表，前端按 parent_ids 构建多父级树"`
}

// ConceptTreeOutput 包装 GET /api/v1/concept-tree 响应。
type ConceptTreeOutput struct {
	Body ConceptTreeBody
}

// ConceptIDInput 定义按概念 ID 读取的路径参数。
type ConceptIDInput struct {
	ID string `path:"id" minLength:"1" doc:"概念稳定 slug ID"`
}

// GetConceptOutput 包装概念完整详情、子级与共现响应。
type GetConceptOutput struct {
	Body app.ConceptDetail
}

// UpsertConceptInput 接收原始 Concept 批次 JSON，透传给共享 JSON Schema 校验引擎。
type UpsertConceptInput struct {
	RawBody []byte         // 配合 Body 保留原始字节且不覆盖 op.RequestBody 自定义 Schema
	Body    map[string]any // 仅用于声明 application/json 内容类型，实际校验由 app.Service 执行
}

// UpsertConceptOutput 包装概念批次写入结果。
type UpsertConceptOutput struct {
	Body app.ConceptBatchResult
}

func (h *Handler) opListConcepts(ctx context.Context, input *ListConceptsInput) (*ListConceptsOutput, error) {
	page, err := app.Query[app.Page[app.ConceptSummary]](ctx, h.opts.Caller, "find_concepts", app.QueryInput{
		Query: strings.TrimSpace(input.Query), Parent: strings.TrimSpace(input.ParentID),
		Level: strings.TrimSpace(input.Level), Limit: input.Limit, Cursor: strings.TrimSpace(input.Cursor),
	})
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &ListConceptsOutput{Body: page}, nil
}

func (h *Handler) opConceptTree(ctx context.Context, _ *struct{}) (*ConceptTreeOutput, error) {
	rows, err := app.ConceptTree(ctx, h.opts.Caller)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &ConceptTreeOutput{Body: ConceptTreeBody{Items: rows}}, nil
}

func (h *Handler) opGetConcept(ctx context.Context, input *ConceptIDInput) (*GetConceptOutput, error) {
	typed, err := app.Query[app.ConceptDetail](ctx, h.opts.Caller, "get_concept", app.QueryInput{ID: strings.TrimSpace(input.ID)})
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &GetConceptOutput{Body: typed}, nil
}

func (h *Handler) opUpsertConcept(ctx context.Context, input *UpsertConceptInput) (*UpsertConceptOutput, error) {
	raw, err := validateRawJSONObject(input.RawBody)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	typed, err := app.CallAs[app.ConceptBatchResult](ctx, h.opts.Caller, "upsert_concept", raw, false)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &UpsertConceptOutput{Body: typed}, nil
}
