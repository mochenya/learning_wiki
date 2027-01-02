package web

import (
	"context"
	"strings"

	"learningwiki/internal/webstate"
)

type patchWebSettingsInput struct {
	Body webstate.SettingsPatch
}

type listAccessLogsInput struct {
	Actor  string `query:"actor" enum:"anonymous,admin" doc:"访问身份过滤"`
	IP     string `query:"ip" doc:"按客户端真实 IP 过滤"`
	Limit  int    `query:"limit" minimum:"1" maximum:"100" doc:"每页条数（默认 20，上限 100）"`
	Cursor string `query:"cursor" doc:"上一页返回的 next_cursor"`
}

type listMCPCallsInput struct {
	Tool   string `query:"tool" doc:"MCP 工具名过滤"`
	Status string `query:"status" enum:"success,business_error,internal_error" doc:"调用结果过滤"`
	IP     string `query:"ip" doc:"按客户端真实 IP 过滤"`
	Limit  int    `query:"limit" minimum:"1" maximum:"100" doc:"每页条数（默认 20，上限 100）"`
	Cursor string `query:"cursor" doc:"上一页返回的 next_cursor"`
}

type listAuthEventsInput struct {
	Event  string `query:"event" enum:"login_ok,login_fail,logout,kick,settings_updated" doc:"事件类型过滤（login_ok、login_fail、logout、kick、settings_updated）"`
	IP     string `query:"ip" doc:"按客户端真实 IP 过滤"`
	Limit  int    `query:"limit" minimum:"1" maximum:"100" doc:"每页条数（默认 20，上限 100）"`
	Cursor string `query:"cursor" doc:"上一页返回的 next_cursor"`
}

func (h *Handler) opGetWebSettings(ctx context.Context, _ *struct{}) (*bodyOutput[webstate.Settings], error) {
	return &bodyOutput[webstate.Settings]{Body: authFromContext(ctx).Settings}, nil
}

func (h *Handler) opPatchWebSettings(ctx context.Context, input *patchWebSettingsInput) (*bodyOutput[webstate.Settings], error) {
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
	return &bodyOutput[webstate.Settings]{Body: updated}, nil
}

func (h *Handler) opListAccessLogs(ctx context.Context, input *listAccessLogsInput) (*bodyOutput[webstate.Page[webstate.AccessLog]], error) {
	page, err := h.state.ListAccessLogs(ctx, webstate.LogQuery{
		Actor:  strings.TrimSpace(input.Actor),
		IP:     strings.TrimSpace(input.IP),
		Limit:  input.Limit,
		Cursor: strings.TrimSpace(input.Cursor),
	})
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &bodyOutput[webstate.Page[webstate.AccessLog]]{Body: page}, nil
}

func (h *Handler) opListAuthEvents(ctx context.Context, input *listAuthEventsInput) (*bodyOutput[webstate.Page[webstate.AuthEvent]], error) {
	page, err := h.state.ListAuthEvents(ctx, webstate.LogQuery{
		Event:  strings.TrimSpace(input.Event),
		IP:     strings.TrimSpace(input.IP),
		Limit:  input.Limit,
		Cursor: strings.TrimSpace(input.Cursor),
	})
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &bodyOutput[webstate.Page[webstate.AuthEvent]]{Body: page}, nil
}

func (h *Handler) opListMCPCalls(ctx context.Context, input *listMCPCallsInput) (*bodyOutput[webstate.Page[webstate.MCPCallLog]], error) {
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
	return &bodyOutput[webstate.Page[webstate.MCPCallLog]]{Body: page}, nil
}
