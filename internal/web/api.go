package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"learningwiki/internal/app"
	"learningwiki/internal/domain"
)

const maxWriteBodyBytes = 2 << 20 // 2 MiB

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

// ConceptTreeOutput 包装 GET /api/v1/concepts/tree 响应。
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

func (h *Handler) registerWikiRoutes(readGroup, writeGroup huma.API) {
	huma.Register(readGroup, huma.Operation{
		OperationID: "get-context",
		Method:      http.MethodGet,
		Path:        "/context",
		Summary:     "按当前问题召回相关历史记录与精简概念目录",
		Description: "管理员已登录可直接调用；开启匿名只读时匿名访客可调用（受 IP 限流）。",
		Tags:        []string{"Wiki"},
		Errors:      []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusUnprocessableEntity, http.StatusTooManyRequests},
	}, h.opGetContext)

	huma.Register(readGroup, huma.Operation{
		OperationID: "list-sessions",
		Method:      http.MethodGet,
		Path:        "/sessions",
		Summary:     "按时间线分页浏览学习会话概览",
		Description: "按 started_at（缺省回退 created_at）倒序返回游标分页结果；概念过滤包含后代并按会话去重。",
		Tags:        []string{"Wiki"},
		Errors:      []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusUnprocessableEntity, http.StatusTooManyRequests},
	}, h.opListSessions)

	huma.Register(readGroup, huma.Operation{
		OperationID: "get-session",
		Method:      http.MethodGet,
		Path:        "/sessions/{id}",
		Summary:     "读取单条学习会话完整详情",
		Description: "匿名只读且 hide_source_locator=true 时仅保留 source.provider，隐藏 url 与 session_id；管理员登录返回完整字段。",
		Tags:        []string{"Wiki"},
		Errors:      []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusTooManyRequests},
	}, h.opGetSession)

	huma.Register(writeGroup, huma.Operation{
		OperationID:      "upsert-session",
		Method:           http.MethodPost,
		Path:             "/sessions",
		Summary:          "新建或局部更新学习会话",
		Description:      "仅管理员可写（匿名只读返回 403 READ_ONLY）。请求体原始透传至共享 JSON Schema 校验引擎；省略 id 为新建（非幂等），传已有 id 为局部补丁。",
		Tags:             []string{"Wiki"},
		MaxBodyBytes:     maxWriteBodyBytes,
		SkipValidateBody: true,
		RequestBody:      embeddedRequestBody("upsert-session.schema.json", "新建或局部更新学习会话请求体"),
		Errors:           []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType},
	}, h.opUpsertSession)

	huma.Register(readGroup, huma.Operation{
		OperationID: "list-concepts",
		Method:      http.MethodGet,
		Path:        "/concepts",
		Summary:     "检索或分页浏览概念目录",
		Description: "无 query 时浏览目录；有 query 时按 ID、标题与别名相关性排序。",
		Tags:        []string{"Wiki"},
		Errors:      []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusUnprocessableEntity, http.StatusTooManyRequests},
	}, h.opListConcepts)

	huma.Register(readGroup, huma.Operation{
		OperationID: "get-concept-tree",
		Method:      http.MethodGet,
		Path:        "/concepts/tree",
		Summary:     "获取全量去重概念数组以构建多父级概念树",
		Description: "服务端自动翻页聚合全部概念，前端按 parent_ids 展开多父级树并避免复制子树。",
		Tags:        []string{"Wiki"},
		Errors:      []int{http.StatusUnauthorized, http.StatusTooManyRequests},
	}, h.opConceptTree)

	huma.Register(readGroup, huma.Operation{
		OperationID: "get-concept",
		Method:      http.MethodGet,
		Path:        "/concepts/{id}",
		Summary:     "读取专题正文、直接子概念、聚合会话数与横向共现",
		Description: "包含 Markdown 正文、直接子概念列表、后代聚合去重后的会话总数及直接共现相关概念。",
		Tags:        []string{"Wiki"},
		Errors:      []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusTooManyRequests},
	}, h.opGetConcept)

	huma.Register(writeGroup, huma.Operation{
		OperationID:      "upsert-concept",
		Method:           http.MethodPost,
		Path:             "/concepts",
		Summary:          "批量创建或修订概念节点",
		Description:      "仅管理员可写（匿名只读返回 403 READ_ONLY）。整批事务原子提交，拒绝自环、环路和重复父级。",
		Tags:             []string{"Wiki"},
		MaxBodyBytes:     maxWriteBodyBytes,
		SkipValidateBody: true,
		RequestBody:      embeddedRequestBody("upsert-concept.schema.json", "批量创建或更新概念请求体"),
		Errors:           []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType},
	}, h.opUpsertConcept)

	huma.Register(readGroup, huma.Operation{
		OperationID: "list-doubts",
		Method:      http.MethodGet,
		Path:        "/doubts",
		Summary:     "分页查询疑惑列表及其引用的用户表达",
		Description: "未传 status 时默认返回 unresolved 与 partial；unknown 需显式传参查询。",
		Tags:        []string{"Wiki"},
		Errors:      []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusUnprocessableEntity, http.StatusTooManyRequests},
	}, h.opListDoubts)
}

func buildSourceParam(provider, srcURL, srcID string) (map[string]string, error) {
	provider = strings.TrimSpace(provider)
	srcURL = strings.TrimSpace(srcURL)
	srcID = strings.TrimSpace(srcID)
	if provider == "" && srcURL == "" && srcID == "" {
		return nil, nil
	}
	if provider == "" {
		return nil, domain.Invalid("provider", "按来源过滤时必须提供 provider")
	}
	src := map[string]string{"provider": provider}
	if srcURL != "" {
		src["url"] = srcURL
	}
	if srcID != "" {
		src["session_id"] = srcID
	}
	return src, nil
}

func decodeAs[T any](v any) (T, error) {
	if typed, ok := v.(T); ok {
		return typed, nil
	}
	var out T
	b, err := json.Marshal(v)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(b, &out)
	return out, err
}

func validateRawJSONObject(body []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || !json.Valid(trimmed) {
		return nil, domain.Invalid("body", "请输入合法的单个 JSON 对象")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	var first any
	if err := dec.Decode(&first); err != nil {
		return nil, domain.Invalid("body", "JSON 格式无效")
	}
	if _, ok := first.(map[string]any); !ok {
		return nil, domain.Invalid("body", "请求体必须是 JSON 对象")
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, domain.Invalid("body", "请求体不能包含尾随内容")
	}
	return trimmed, nil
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
		var p *domain.Problem
		if input.DryRun && !errors.As(err, &p) && strings.Contains(err.Error(), "dry-run") {
			return nil, h.toHumaError(ctx, domain.Invalid("dry_run", err.Error()))
		}
		return nil, h.toHumaError(ctx, err)
	}
	typed, err := decodeAs[app.SessionResult](out)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &UpsertSessionOutput{Body: typed}, nil
}

func (h *Handler) opListConcepts(ctx context.Context, input *ListConceptsInput) (*ListConceptsOutput, error) {
	params := map[string]any{}
	if v := strings.TrimSpace(input.Query); v != "" {
		params["query"] = v
	}
	if v := strings.TrimSpace(input.ParentID); v != "" {
		params["parent_id"] = v
	}
	if v := strings.TrimSpace(input.Level); v != "" {
		params["level"] = v
	}
	if v := strings.TrimSpace(input.Cursor); v != "" {
		params["cursor"] = v
	}
	if input.Limit > 0 {
		params["limit"] = input.Limit
	}
	raw, _ := json.Marshal(params)
	out, err := h.opts.Caller.Call(ctx, "find_concepts", raw, false)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	typed, err := decodeAs[app.Page[app.ConceptSummary]](out)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &ListConceptsOutput{Body: typed}, nil
}

func (h *Handler) opConceptTree(ctx context.Context, _ *struct{}) (*ConceptTreeOutput, error) {
	rows := []app.ConceptSummary{}
	args := map[string]any{"limit": 100}
	for {
		raw, _ := json.Marshal(args)
		out, err := h.opts.Caller.Call(ctx, "find_concepts", raw, false)
		if err != nil {
			return nil, h.toHumaError(ctx, err)
		}
		page, err := decodeAs[app.Page[app.ConceptSummary]](out)
		if err != nil {
			return nil, h.toHumaError(ctx, err)
		}
		rows = append(rows, page.Items...)
		if page.NextCursor == "" {
			break
		}
		args["cursor"] = page.NextCursor
	}
	return &ConceptTreeOutput{Body: ConceptTreeBody{Items: rows}}, nil
}

func (h *Handler) opGetConcept(ctx context.Context, input *ConceptIDInput) (*GetConceptOutput, error) {
	raw, _ := json.Marshal(map[string]string{"id": strings.TrimSpace(input.ID)})
	out, err := h.opts.Caller.Call(ctx, "get_concept", raw, false)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	typed, err := decodeAs[app.ConceptDetail](out)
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
	out, err := h.opts.Caller.Call(ctx, "upsert_concept", raw, false)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	typed, err := decodeAs[app.ConceptBatchResult](out)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &UpsertConceptOutput{Body: typed}, nil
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
