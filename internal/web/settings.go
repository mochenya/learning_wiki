package web

import (
	"context"
	"strings"

	"learningwiki/internal/webstate"
)

// WebSettingsOutput 包装 Web 动态设置响应。
type WebSettingsOutput struct {
	Body webstate.Settings
}

// PatchWebSettingsInput 定义局部更新 Web 设置输入。
type PatchWebSettingsInput struct {
	Body webstate.SettingsPatch
}

// ListAccessLogsInput 定义访问日志分页查询参数。
type ListAccessLogsInput struct {
	Actor  string `query:"actor" enum:"anonymous,admin" doc:"访问身份过滤"`
	IP     string `query:"ip" doc:"按客户端真实 IP 过滤"`
	Limit  int    `query:"limit" minimum:"1" maximum:"100" doc:"每页条数（默认 20，上限 100）"`
	Cursor string `query:"cursor" doc:"上一页返回的 next_cursor"`
}

// ListAccessLogsOutput 包装访问日志分页响应。
type ListAccessLogsOutput struct {
	Body webstate.Page[webstate.AccessLog]
}

// ListMCPCallsInput 定义 MCP 工具调用分页与过滤参数。
type ListMCPCallsInput struct {
	Tool   string `query:"tool" doc:"MCP 工具名过滤"`
	Status string `query:"status" enum:"success,business_error,internal_error" doc:"调用结果过滤"`
	IP     string `query:"ip" doc:"按客户端真实 IP 过滤"`
	Limit  int    `query:"limit" minimum:"1" maximum:"100" doc:"每页条数（默认 20，上限 100）"`
	Cursor string `query:"cursor" doc:"上一页返回的 next_cursor"`
}

// ListMCPCallsOutput 包装 MCP 工具调用分页响应。
type ListMCPCallsOutput struct {
	Body webstate.Page[webstate.MCPCallLog]
}

// ListAuthEventsInput 定义安全审计事件分页查询参数。
type ListAuthEventsInput struct {
	Event  string `query:"event" enum:"login_ok,login_fail,logout,kick,settings_updated" doc:"事件类型过滤（login_ok、login_fail、logout、kick、settings_updated）"`
	IP     string `query:"ip" doc:"按客户端真实 IP 过滤"`
	Limit  int    `query:"limit" minimum:"1" maximum:"100" doc:"每页条数（默认 20，上限 100）"`
	Cursor string `query:"cursor" doc:"上一页返回的 next_cursor"`
}

// ListAuthEventsOutput 包装安全审计事件分页响应。
type ListAuthEventsOutput struct {
	Body webstate.Page[webstate.AuthEvent]
}

func (h *Handler) opGetWebSettings(ctx context.Context, _ *struct{}) (*WebSettingsOutput, error) {
	return &WebSettingsOutput{Body: authFromContext(ctx).Settings}, nil
}

func (h *Handler) opPatchWebSettings(ctx context.Context, input *PatchWebSettingsInput) (*WebSettingsOutput, error) {
	ai := authFromContext(ctx)
	now := h.now()
	updated, changes, err := h.state.PatchSettings(ctx, input.Body, now)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	if len(changes) > 0 {
		h.recordAuthEvent(ctx, webstate.AuthEvent{
			Event:     "settings_updated",
			IP:        ai.IP,
			UserAgent: ai.UserAgent,
			SessionID: ai.Session.ID,
			Detail:    strings.Join(changes, "; "),
		}, now)
	}
	return &WebSettingsOutput{Body: updated}, nil
}

func (h *Handler) opListAccessLogs(ctx context.Context, input *ListAccessLogsInput) (*ListAccessLogsOutput, error) {
	page, err := h.state.ListAccessLogs(ctx, webstate.LogQuery{
		Actor:  strings.TrimSpace(input.Actor),
		IP:     strings.TrimSpace(input.IP),
		Limit:  input.Limit,
		Cursor: strings.TrimSpace(input.Cursor),
	})
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &ListAccessLogsOutput{Body: page}, nil
}

func (h *Handler) opListAuthEvents(ctx context.Context, input *ListAuthEventsInput) (*ListAuthEventsOutput, error) {
	page, err := h.state.ListAuthEvents(ctx, webstate.LogQuery{
		Event:  strings.TrimSpace(input.Event),
		IP:     strings.TrimSpace(input.IP),
		Limit:  input.Limit,
		Cursor: strings.TrimSpace(input.Cursor),
	})
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &ListAuthEventsOutput{Body: page}, nil
}

func (h *Handler) opListMCPCalls(ctx context.Context, input *ListMCPCallsInput) (*ListMCPCallsOutput, error) {
	page, err := h.state.ListMCPCalls(ctx, webstate.LogQuery{
		Tool:   strings.TrimSpace(input.Tool),
		Status: strings.TrimSpace(input.Status),
		IP:     strings.TrimSpace(input.IP),
		Limit:  input.Limit,
		Cursor: strings.TrimSpace(input.Cursor),
	})
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &ListMCPCallsOutput{Body: page}, nil
}
