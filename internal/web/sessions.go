package web

import (
	"context"
	"encoding/json"
	"strings"

	"learningwiki/internal/app"
	"learningwiki/internal/domain"
)

// GetContextInput 定义 GET /api/v1/context 的查询参数。
type GetContextInput struct {
	Query           string `query:"query" required:"true" minLength:"1" doc:"当前学习主题或检索词"`
	Limit           int    `query:"limit" minimum:"1" maximum:"10" doc:"最多返回的相关会话数（默认 3，上限 10）"`
	Provider        string `query:"provider" doc:"外部对话平台（如 chatgpt、codex）"`
	SourceURL       string `query:"source_url" doc:"外部对话链接（需配合 provider）"`
	SourceSessionID string `query:"source_session_id" doc:"外部线程 ID（需配合 provider）"`
}

// GetContextOutput 包装 get_context 强类型响应。
type GetContextOutput struct {
	Body app.ContextResult
}

// ListSessionsInput 定义 GET /api/v1/sessions 的过滤与分页参数。
type ListSessionsInput struct {
	Query           string `query:"query" doc:"全文检索关键词"`
	ConceptID       string `query:"concept_id" doc:"按概念及其后代过滤"`
	Provider        string `query:"provider" doc:"外部对话平台"`
	SourceURL       string `query:"source_url" doc:"外部对话链接（需配合 provider）"`
	SourceSessionID string `query:"source_session_id" doc:"外部线程 ID（需配合 provider）"`
	From            string `query:"from" doc:"起始时间（RFC3339，含）"`
	To              string `query:"to" doc:"结束时间（RFC3339，不含）"`
	Limit           int    `query:"limit" minimum:"1" maximum:"100" doc:"每页条数（默认 20，上限 100）"`
	Cursor          string `query:"cursor" doc:"上一页返回的 next_cursor"`
}

// ListSessionsOutput 包装会话分页列表响应。
type ListSessionsOutput struct {
	Body app.Page[app.SessionSummary]
}

// SessionIDInput 定义按会话 ID 读取的路径参数。
type SessionIDInput struct {
	ID string `path:"id" minLength:"1" doc:"学习会话 Wiki ID"`
}

// GetSessionOutput 包装单条会话完整详情响应。
type GetSessionOutput struct {
	Body domain.Session
}

// UpsertSessionInput 接收原始 Session JSON，透传给共享 JSON Schema 校验引擎。
type UpsertSessionInput struct {
	DryRun  bool           `query:"dry_run" doc:"仅预览合并结果不落库（仅本地模式支持）"`
	RawBody []byte         // 配合 Body 保留原始字节且不覆盖 op.RequestBody 自定义 Schema
	Body    map[string]any // 仅用于声明 application/json 内容类型，实际校验由 app.Service 执行
}

// UpsertSessionOutput 包装会话写入或预览结果。
type UpsertSessionOutput struct {
	Body app.SessionResult
}

func (h *Handler) opGetContext(ctx context.Context, input *GetContextInput) (*GetContextOutput, error) {
	params := map[string]any{"query": strings.TrimSpace(input.Query)}
	if input.Limit > 0 {
		params["limit"] = input.Limit
	}
	if src, err := buildSourceParam(input.Provider, input.SourceURL, input.SourceSessionID); err != nil {
		return nil, h.toHumaError(ctx, err)
	} else if src != nil {
		params["source"] = src
	}
	raw, _ := json.Marshal(params)
	out, err := h.opts.Caller.Call(ctx, "get_context", raw, false)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	typed, err := decodeAs[app.ContextResult](out)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &GetContextOutput{Body: typed}, nil
}

func (h *Handler) opListSessions(ctx context.Context, input *ListSessionsInput) (*ListSessionsOutput, error) {
	params := map[string]any{}
	if v := strings.TrimSpace(input.Query); v != "" {
		params["query"] = v
	}
	if v := strings.TrimSpace(input.ConceptID); v != "" {
		params["concept_id"] = v
	}
	if v := strings.TrimSpace(input.From); v != "" {
		params["from"] = v
	}
	if v := strings.TrimSpace(input.To); v != "" {
		params["to"] = v
	}
	if v := strings.TrimSpace(input.Cursor); v != "" {
		params["cursor"] = v
	}
	if input.Limit > 0 {
		params["limit"] = input.Limit
	}
	if src, err := buildSourceParam(input.Provider, input.SourceURL, input.SourceSessionID); err != nil {
		return nil, h.toHumaError(ctx, err)
	} else if src != nil {
		params["source"] = src
	}
	raw, _ := json.Marshal(params)
	out, err := h.opts.Caller.Call(ctx, "list_sessions", raw, false)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	typed, err := decodeAs[app.Page[app.SessionSummary]](out)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &ListSessionsOutput{Body: typed}, nil
}

func (h *Handler) opGetSession(ctx context.Context, input *SessionIDInput) (*GetSessionOutput, error) {
	raw, _ := json.Marshal(map[string]string{"id": strings.TrimSpace(input.ID)})
	out, err := h.opts.Caller.Call(ctx, "get_session", raw, false)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	sess, err := decodeAs[domain.Session](out)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	ai := authFromContext(ctx)
	if !ai.Authenticated && ai.Settings.HideSourceLocator {
		sess.Source.URL = ""
		sess.Source.SessionID = ""
	}
	return &GetSessionOutput{Body: sess}, nil
}

func (h *Handler) opUpsertSession(ctx context.Context, input *UpsertSessionInput) (*UpsertSessionOutput, error) {
	raw, err := validateRawJSONObject(input.RawBody)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	out, err := h.opts.Caller.Call(ctx, "upsert_session", raw, input.DryRun)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	typed, err := decodeAs[app.SessionResult](out)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &UpsertSessionOutput{Body: typed}, nil
}
