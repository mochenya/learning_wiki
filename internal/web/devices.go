package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"learningwiki/internal/domain"
	"learningwiki/internal/webstate"
)

// AuthSessionListBody 包装活跃登录设备列表。
type AuthSessionListBody struct {
	Items []webstate.WebSession `json:"items" doc:"按最近活跃倒序排列的有效设备会话列表"`
}

// AuthSessionListOutput 包装 GET /api/v1/auth/sessions 响应。
type AuthSessionListOutput struct {
	Body AuthSessionListBody
}

// AuthSessionIDInput 定义按会话 ID 踢设备的路径参数。
type AuthSessionIDInput struct {
	ID string `path:"id" minLength:"1" doc:"对外展示的 Web 会话 ID（ws_ 前缀）"`
}

// RenameAuthSessionBody 定义修改设备会话备注名的请求体。
type RenameAuthSessionBody struct {
	DeviceName string `json:"device_name" minLength:"1" maxLength:"64" doc:"新的设备备注名（1~64 字符，不覆盖原始 User-Agent）"`
}

// RenameAuthSessionInput 定义 PATCH /api/v1/auth/sessions/{id} 输入。
type RenameAuthSessionInput struct {
	ID   string `path:"id" minLength:"1" doc:"对外展示的 Web 会话 ID（ws_ 前缀）"`
	Body RenameAuthSessionBody
}

// RenameAuthSessionOutput 包装改名后的设备会话信息。
type RenameAuthSessionOutput struct {
	Body webstate.WebSession
}

// RevokeSessionOutput 包装单设备注销响应，踢掉当前设备时同时清理 Cookie。
type RevokeSessionOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

// RevokeOtherSessionsInput 定义批量踢掉其他设备的查询参数。
type RevokeOtherSessionsInput struct {
	Others bool `query:"others" required:"true" doc:"必须显式传 true 以确认注销除当前外的全部会话"`
}

// RevokeOtherSessionsBody 描述批量注销数量。
type RevokeOtherSessionsBody struct {
	Revoked int64 `json:"revoked" doc:"实际注销的设备会话数量"`
}

// RevokeOtherSessionsOutput 包装批量踢设备响应。
type RevokeOtherSessionsOutput struct {
	Body RevokeOtherSessionsBody
}

func (h *Handler) opListAuthSessions(ctx context.Context, _ *struct{}) (*AuthSessionListOutput, error) {
	ai := authFromContext(ctx)
	items, err := h.state.ListSessions(ctx, ai.Session.ID, h.validFingerprints(), h.now())
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &AuthSessionListOutput{Body: AuthSessionListBody{Items: items}}, nil
}

func (h *Handler) opRenameAuthSession(ctx context.Context, input *RenameAuthSessionInput) (*RenameAuthSessionOutput, error) {
	ai := authFromContext(ctx)
	id := strings.TrimSpace(input.ID)
	name := CleanDeviceName(input.Body.DeviceName)
	if name == "" {
		return nil, h.toHumaError(ctx, domain.Invalid("device_name", "设备备注名不能为空"))
	}
	updated, ok, err := h.state.RenameSession(ctx, id, name, h.validFingerprints(), h.now())
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	if !ok {
		return nil, h.toHumaError(ctx, &domain.Problem{Code: "NOT_FOUND", Field: "id", Message: "找不到指定登录会话"})
	}
	updated.Current = updated.ID == ai.Session.ID
	return &RenameAuthSessionOutput{Body: updated}, nil
}

func (h *Handler) opRevokeAuthSession(ctx context.Context, input *AuthSessionIDInput) (*RevokeSessionOutput, error) {
	ai := authFromContext(ctx)
	id := strings.TrimSpace(input.ID)
	ok, err := h.state.RevokeSession(ctx, id)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	if !ok {
		return nil, h.toHumaError(ctx, &domain.Problem{Code: "NOT_FOUND", Field: "id", Message: "找不到指定登录会话"})
	}
	h.recordAuthEvent(ctx, webstate.AuthEvent{
		Event:     "kick",
		IP:        ai.IP,
		UserAgent: ai.UserAgent,
		SessionID: ai.Session.ID,
		Detail:    "revoked " + id,
	}, h.now())
	out := &RevokeSessionOutput{}
	if id == ai.Session.ID {
		out.SetCookie = []http.Cookie{h.buildClearCookie(requestFromContext(ctx))}
	}
	return out, nil
}

func (h *Handler) opRevokeOtherAuthSessions(ctx context.Context, input *RevokeOtherSessionsInput) (*RevokeOtherSessionsOutput, error) {
	if !input.Others {
		return nil, h.toHumaError(ctx, domain.Invalid("others", "批量踢下线请显式传入 ?others=true"))
	}
	ai := authFromContext(ctx)
	revoked, err := h.state.RevokeOtherSessions(ctx, ai.Session.ID)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	h.recordAuthEvent(ctx, webstate.AuthEvent{
		Event:     "kick",
		IP:        ai.IP,
		UserAgent: ai.UserAgent,
		SessionID: ai.Session.ID,
		Detail:    "revoked others: " + strconv.FormatInt(revoked, 10),
	}, h.now())
	return &RevokeOtherSessionsOutput{Body: RevokeOtherSessionsBody{Revoked: revoked}}, nil
}
