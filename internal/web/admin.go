package web

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"learningwiki/internal/webstate"
)

func (h *Handler) registerAuthAndAdminRoutes(publicGroup, adminGroup, localGroup huma.API) {
	h.registerOAuth(adminGroup)
	h.registerSystem(adminGroup)
	huma.Register(publicGroup, huma.Operation{
		OperationID: "get-meta",
		Method:      http.MethodGet,
		Path:        "/meta",
		Summary:     "获取当前站点能力、匿名开关与登录态元信息",
		Description: "公开接口，供前端初始化页面状态；未登录时不暴露 mode 与程序版本。",
		Tags:        []string{"Auth"},
	}, h.opMeta)

	huma.Register(publicGroup, huma.Operation{
		OperationID:  "login",
		Method:       http.MethodPost,
		Path:         "/auth/login",
		Summary:      "验证静态密钥并创建有状态设备会话 Cookie",
		Description:  "按真实客户端 IP 限流（5 次/分钟）；成功后写入 web_sessions 并下发 HttpOnly + SameSite=Lax Cookie。",
		Tags:         []string{"Auth"},
		MaxBodyBytes: 64 << 10,
		Errors:       []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity, http.StatusTooManyRequests, http.StatusServiceUnavailable},
	}, h.opLogin)

	huma.Register(adminGroup, huma.Operation{
		OperationID:   "logout",
		Method:        http.MethodPost,
		Path:          "/auth/logout",
		Summary:       "退出当前设备，立即在服务端与浏览器端失效会话",
		Description:   "删除当前 web_sessions 记录并下发 Max-Age=-1 清空 lw_session Cookie。",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusUnauthorized, http.StatusForbidden},
	}, h.opLogout)

	huma.Register(adminGroup, huma.Operation{
		OperationID: "list-auth-sessions",
		Method:      http.MethodGet,
		Path:        "/auth/sessions",
		Summary:     "列出全部活跃登录设备与 IP",
		Description: "仅管理员可访问；返回与当前主密钥指纹匹配的全部未过期设备，包含可修改备注名、原始 User-Agent 及 current=true 标记。",
		Tags:        []string{"Auth"},
		Errors:      []int{http.StatusUnauthorized},
	}, h.opListAuthSessions)

	huma.Register(adminGroup, huma.Operation{
		OperationID:  "rename-auth-session",
		Method:       http.MethodPatch,
		Path:         "/auth/sessions/{id}",
		Summary:      "修改指定登录设备的自定义备注名",
		Description:  "可修改当前设备（含本机一次性登录会话）或其他已登录设备的 device_name，不覆盖原始只读 User-Agent。",
		Tags:         []string{"Auth"},
		MaxBodyBytes: 16 << 10,
		Errors:       []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity},
	}, h.opRenameAuthSession)

	huma.Register(adminGroup, huma.Operation{
		OperationID:   "revoke-auth-session",
		Method:        http.MethodDelete,
		Path:          "/auth/sessions/{id}",
		Summary:       "踢掉指定登录设备，使其 Cookie 立即失效",
		Description:   "立即从 web_sessions 删除目标会话；若目标为当前设备，响应同时清空 lw_session Cookie。",
		Tags:          []string{"Auth"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
	}, h.opRevokeAuthSession)

	huma.Register(adminGroup, huma.Operation{
		OperationID: "revoke-other-auth-sessions",
		Method:      http.MethodDelete,
		Path:        "/auth/sessions",
		Summary:     "一键踢掉除当前设备外的全部会话",
		Description: "需显式传 ?others=true 防误触，保留当前会话并注销其余全部设备。",
		Tags:        []string{"Auth"},
		Errors:      []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity},
	}, h.opRevokeOtherAuthSessions)

	huma.Register(adminGroup, huma.Operation{
		OperationID: "get-web-settings",
		Method:      http.MethodGet,
		Path:        "/web/settings",
		Summary:     "读取当前生效的 Web 动态站点设置",
		Description: "仅管理员可访问；从独立 web.db 读取，未持久化项回退到安全默认值。",
		Tags:        []string{"Settings"},
		Errors:      []int{http.StatusUnauthorized},
	}, h.opGetWebSettings)

	huma.Register(adminGroup, huma.Operation{
		OperationID:  "patch-web-settings",
		Method:       http.MethodPatch,
		Path:         "/web/settings",
		Summary:      "热更新白名单 Web 动态设置",
		Description:  "仅管理员可修改，立即生效无需重启服务；记录 settings_updated 审计事件。",
		Tags:         []string{"Settings"},
		MaxBodyBytes: 64 << 10,
		Errors:       []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity},
	}, h.opPatchWebSettings)

	huma.Register(adminGroup, huma.Operation{
		OperationID: "list-access-logs",
		Method:      http.MethodGet,
		Path:        "/web/logs/access",
		Summary:     "分页查看 Web API 访问日志",
		Description: "仅管理员可访问；自动跳过静态资源、/api/v1/meta 与日志查询自身，按时间倒序游标分页。",
		Tags:        []string{"Audit"},
		Errors:      []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusUnprocessableEntity},
	}, h.opListAccessLogs)

	huma.Register(adminGroup, huma.Operation{
		OperationID: "list-auth-events",
		Method:      http.MethodGet,
		Path:        "/web/logs/auth",
		Summary:     "分页查看安全审计事件",
		Description: "仅管理员可访问；记录 login_ok、login_fail、logout、kick 与 settings_updated。",
		Tags:        []string{"Audit"},
		Errors:      []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusUnprocessableEntity},
	}, h.opListAuthEvents)

	huma.Register(adminGroup, huma.Operation{
		OperationID: "list-mcp-tool-calls",
		Method:      http.MethodGet,
		Path:        "/web/logs/mcp",
		Summary:     "分页查看 MCP 工具调用记录",
		Description: "仅管理员可访问；只保存工具名、客户端、结果、耗时和写入动作等脱敏元数据，不保存工具参数或学习正文。",
		Tags:        []string{"Audit"},
		Errors:      []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusUnprocessableEntity},
	}, h.opListMCPCalls)

	if localGroup != nil {
		huma.Register(localGroup, huma.Operation{
			OperationID: "get-local-config",
			Method:      http.MethodGet,
			Path:        "/config",
			Summary:     "读取本机 config.toml 安全视图",
			Description: "仅本机回环启动 learningwiki web 时注册，公网常驻模式不存在此路由。",
			Tags:        []string{"LocalAdmin"},
			Errors:      []int{http.StatusUnauthorized},
		}, h.opLocalGetConfig)

		huma.Register(localGroup, huma.Operation{
			OperationID:  "save-local-config",
			Method:       http.MethodPut,
			Path:         "/config",
			Summary:      "校验并原子写回本机 config.toml",
			Description:  "仅本机回环模式存在；复用 config.Save 校验与原子替换，不保存明文凭据。",
			Tags:         []string{"LocalAdmin"},
			MaxBodyBytes: 256 << 10,
			Errors:       []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity},
		}, h.opLocalSaveConfig)

		huma.Register(localGroup, huma.Operation{
			OperationID: "local-doctor",
			Method:      http.MethodGet,
			Path:        "/doctor",
			Summary:     "执行本机 SQLite 或远程连接诊断",
			Description: "仅本机回环模式存在；local 模式检查外键与 FTS5，remote 模式检查 MCP 握手。",
			Tags:        []string{"LocalAdmin"},
			Errors:      []int{http.StatusUnauthorized},
		}, h.opLocalDoctor)

		huma.Register(localGroup, huma.Operation{
			OperationID:  "local-backup",
			Method:       http.MethodPost,
			Path:         "/backup",
			Summary:      "备份本地学习库到新文件",
			Description:  "仅本机 local 模式支持；使用 VACUUM INTO 写入一致性快照，目标文件已存在时拒绝覆盖。",
			Tags:         []string{"LocalAdmin"},
			MaxBodyBytes: 64 << 10,
			Errors:       []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity},
		}, h.opLocalBackup)
	}
}

// recordAuthEvent 写入安全审计事件；失败时降级记录 WARN 日志，不阻断主流程。
func (h *Handler) recordAuthEvent(ctx context.Context, ev webstate.AuthEvent, now time.Time) {
	if err := h.state.RecordAuthEvent(ctx, ev, now); err != nil {
		h.logWarn(ctx, "record auth event failed", err, slog.String("event", ev.Event))
	}
}
