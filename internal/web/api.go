package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"learningwiki/internal/domain"
)

const maxWriteBodyBytes = 2 << 20 // 2 MiB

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
		Path:        "/concept-tree",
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
	// 保留原始字节，完整的字段校验交给共享 Schema。
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return nil, domain.Invalid("body", "请输入合法的单个 JSON 对象")
	}
	return trimmed, nil
}
