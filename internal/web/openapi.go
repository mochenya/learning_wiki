package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humagin"
	"github.com/gin-gonic/gin"

	"learningwiki/docs"
	"learningwiki/internal/domain"
)

func init() {
	// 禁止 Gin 向 stdout 输出调试路由表，遵守“日志只写 stderr”规范。
	gin.SetMode(gin.ReleaseMode)

	// 响应数组均按非空切片初始化，关闭默认 nullable 避免前端 TS 生成无意义的 `T[] | null`。
	huma.DefaultArrayNullable = false

	// 覆写 Huma 错误工厂，统一使用项目现有的 domain.Problem 契约。
	huma.NewError = newHumaProblemError
}

// ProblemError 桥接 domain.Problem 与 huma.StatusError，保持错误响应契约一致。
type ProblemError struct {
	status int
	domain.Problem
}

// Error 实现 error 接口。
func (e *ProblemError) Error() string { return e.Problem.Message }

// GetStatus 实现 huma.StatusError 接口。
func (e *ProblemError) GetStatus() int { return e.status }

func newHumaProblemError(status int, msg string, errs ...error) huma.StatusError {
	for _, err := range errs {
		var p *domain.Problem
		if errors.As(err, &p) && p != nil && p.Code != "" {
			st := status
			if st == 0 {
				st = problemHTTPStatus(p.Code)
			}
			return &ProblemError{status: st, Problem: *p}
		}
	}
	field := ""
	detailMsg := msg
	for _, err := range errs {
		if err == nil {
			continue
		}
		var ed *huma.ErrorDetail
		if errors.As(err, &ed) && ed != nil {
			field = cleanHumaFieldLocation(ed.Location)
			if ed.Message != "" {
				detailMsg = ed.Message
			}
			break
		}
		if detailMsg == "" {
			detailMsg = err.Error()
		}
	}
	if detailMsg == "" {
		detailMsg = http.StatusText(status)
	}
	return &ProblemError{
		status: status,
		Problem: domain.Problem{
			Code:    httpStatusToProblemCode(status),
			Field:   field,
			Message: detailMsg,
		},
	}
}

func cleanHumaFieldLocation(loc string) string {
	for _, prefix := range []string{"query.", "path.", "body.", "header."} {
		if strings.HasPrefix(loc, prefix) {
			return strings.TrimPrefix(loc, prefix)
		}
	}
	return loc
}

func httpStatusToProblemCode(status int) string {
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType:
		return "INVALID_INPUT"
	case http.StatusUnauthorized:
		return "UNAUTHORIZED"
	case http.StatusForbidden:
		return "FORBIDDEN"
	case http.StatusNotFound:
		return "NOT_FOUND"
	case http.StatusConflict:
		return "CONFLICT"
	case http.StatusTooManyRequests:
		return "RATE_LIMITED"
	case http.StatusServiceUnavailable:
		return "AUTH_NOT_CONFIGURED"
	default:
		return "INTERNAL_ERROR"
	}
}

func problemHTTPStatus(code string) int {
	switch code {
	case "INVALID_INPUT", "INVALID_REFERENCE":
		return http.StatusBadRequest
	case "UNAUTHORIZED":
		return http.StatusUnauthorized
	case "READ_ONLY", "FORBIDDEN":
		return http.StatusForbidden
	case "SESSION_NOT_FOUND", "CONCEPT_NOT_FOUND", "NOT_FOUND":
		return http.StatusNotFound
	case "EXPRESSION_CONFLICT", "CONCEPT_CONFLICT", "CONCEPT_CYCLE", "CONFLICT":
		return http.StatusConflict
	case "RATE_LIMITED":
		return http.StatusTooManyRequests
	case "AUTH_NOT_CONFIGURED":
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

func writeHumaProblem(api huma.API, ctx huma.Context, p *domain.Problem) {
	status := problemHTTPStatus(p.Code)
	_ = huma.WriteErr(api, ctx, status, p.Message, p)
}

func abortGinProblem(c *gin.Context, err error) {
	var p *domain.Problem
	if !errors.As(err, &p) || p == nil || p.Code == "" {
		p = &domain.Problem{
			Code:    "INTERNAL_ERROR",
			Message: "请求未能完成",
			Hint:    "请稍后重试或检查服务端日志。",
		}
	}
	c.Header("Cache-Control", "no-store")
	c.AbortWithStatusJSON(problemHTTPStatus(p.Code), p)
}

func newHumaConfig(version string) huma.Config {
	cfg := huma.DefaultConfig("Learning Wiki Web API", version)
	cfg.Info.Description = "Learning Wiki 浏览器端 Web API v1：复用共享用例、有状态设备会话、匿名只读开关与独立运行态存储。"
	cfg.DocsRenderer = huma.DocsRendererScalar
	cfg.RejectUnknownQueryParameters = true
	cfg.Transformers = nil
	cfg.CreateHooks = nil
	// 仅启用 JSON 协商，避免非预期内容类型。
	cfg.Formats = map[string]huma.Format{
		"application/json": huma.DefaultJSONFormat,
		"json":             huma.DefaultJSONFormat,
	}
	cfg.DefaultFormat = "application/json"
	return cfg
}

// ExportOpenAPI 离线导出标准 OpenAPI 3.1 JSON，用于 make openapi 与前端类型生成。
func ExportOpenAPI(includeLocal bool) ([]byte, error) {
	r := gin.New()
	api := humagin.New(r, newHumaConfig("v1"))
	stub := &Handler{api: api}
	publicGroup := huma.NewGroup(api, "/api/v1")
	readGroup := huma.NewGroup(api, "/api/v1")
	writeGroup := huma.NewGroup(api, "/api/v1")
	adminGroup := huma.NewGroup(api, "/api/v1")
	var localGroup huma.API
	if includeLocal {
		localGroup = huma.NewGroup(api, "/api/v1/local")
	}
	stub.registerWikiRoutes(readGroup, writeGroup)
	stub.registerAuthAndAdminRoutes(publicGroup, adminGroup, localGroup)

	raw, err := api.OpenAPI().MarshalJSON()
	if err != nil {
		return nil, err
	}
	var pretty json.RawMessage = raw
	return json.MarshalIndent(pretty, "", "  ")
}

// embeddedRequestBody 读取 docs/ 中作为唯一真源的 JSON Schema 并挂入 OpenAPI 请求体定义。
func embeddedRequestBody(fileName, desc string) *huma.RequestBody {
	raw, err := docs.Schemas.ReadFile(fileName)
	if err != nil {
		return &huma.RequestBody{
			Description: desc,
			Required:    true,
			Content: map[string]*huma.MediaType{
				"application/json": {Schema: &huma.Schema{Type: huma.TypeObject}},
			},
		}
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return &huma.RequestBody{
			Description: desc,
			Required:    true,
			Content: map[string]*huma.MediaType{
				"application/json": {Schema: &huma.Schema{Type: huma.TypeObject}},
			},
		}
	}
	defs, _ := obj["$defs"].(map[string]any)
	return &huma.RequestBody{
		Description: desc,
		Required:    true,
		Content: map[string]*huma.MediaType{
			"application/json": {Schema: convertJSONSchema(obj, defs, nil)},
		},
	}
}

func convertJSONSchema(m map[string]any, defs map[string]any, seen map[string]bool) *huma.Schema {
	// 展开本地 #/$defs/ 引用，避免写入请求体的数组元素退化为空对象 {}。
	if ref, ok := m["$ref"].(string); ok && strings.HasPrefix(ref, "#/$defs/") {
		name := strings.TrimPrefix(ref, "#/$defs/")
		if !seen[name] {
			if target, ok := defs[name].(map[string]any); ok {
				nextSeen := make(map[string]bool, len(seen)+1)
				for k, v := range seen {
					nextSeen[k] = v
				}
				nextSeen[name] = true
				merged := make(map[string]any, len(target)+len(m))
				for k, v := range target {
					merged[k] = v
				}
				for k, v := range m {
					if k != "$ref" {
						merged[k] = v
					}
				}
				return convertJSONSchema(merged, defs, nextSeen)
			}
		}
	}

	s := &huma.Schema{}
	if v, ok := m["type"].(string); ok {
		s.Type = v
	}
	if v, ok := m["title"].(string); ok {
		s.Title = v
	}
	if v, ok := m["description"].(string); ok {
		s.Description = v
	}
	if v, ok := m["format"].(string); ok {
		s.Format = v
	}
	if v, ok := m["pattern"].(string); ok {
		s.Pattern = v
	}
	if v, ok := m["enum"].([]any); ok {
		s.Enum = v
	}
	if v, ok := m["examples"].([]any); ok {
		s.Examples = v
	}
	if v, ok := m["required"].([]any); ok {
		for _, item := range v {
			if str, ok := item.(string); ok {
				s.Required = append(s.Required, str)
			}
		}
	}
	if v, ok := m["additionalProperties"]; ok {
		s.AdditionalProperties = v
	}
	if v, ok := m["minLength"].(float64); ok {
		n := int(v)
		s.MinLength = &n
	}
	if v, ok := m["maxLength"].(float64); ok {
		n := int(v)
		s.MaxLength = &n
	}
	if v, ok := m["minItems"].(float64); ok {
		n := int(v)
		s.MinItems = &n
	}
	if v, ok := m["maxItems"].(float64); ok {
		n := int(v)
		s.MaxItems = &n
	}
	if v, ok := m["minimum"].(float64); ok {
		n := v
		s.Minimum = &n
	}
	if v, ok := m["maximum"].(float64); ok {
		n := v
		s.Maximum = &n
	}
	if props, ok := m["properties"].(map[string]any); ok {
		s.Properties = make(map[string]*huma.Schema, len(props))
		for k, val := range props {
			if sub, ok := val.(map[string]any); ok {
				s.Properties[k] = convertJSONSchema(sub, defs, seen)
			}
		}
	}
	if items, ok := m["items"].(map[string]any); ok {
		s.Items = convertJSONSchema(items, defs, seen)
	}
	return s
}
