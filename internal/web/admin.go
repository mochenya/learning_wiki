package web

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"

	"learningwiki/internal/buildinfo"
	"learningwiki/internal/config"
	"learningwiki/internal/domain"
	"learningwiki/internal/webstate"
)

// MetaBody 描述 GET /api/v1/meta 返回的站点能力与登录态声明。
type MetaBody struct {
	Authenticated   bool   `json:"authenticated" doc:"当前请求是否已通过管理员会话 Cookie 鉴权"`
	ReadOnly        bool   `json:"read_only" doc:"为 true 表示处于匿名只读态（未登录且已开启匿名访问）"`
	AllowAnonymous  bool   `json:"allow_anonymous" doc:"站点当前是否允许匿名只读访问"`
	CanLogin        bool   `json:"can_login" doc:"服务端是否已配置静态密钥以支持 POST /api/v1/auth/login"`
	CanManageConfig bool   `json:"can_manage_config" doc:"仅本机回环模式且已登录时为 true，前端据此显示本机配置管理页"`
	SiteTitle       string `json:"site_title" doc:"站点展示标题"`
	SiteSubtitle    string `json:"site_subtitle" doc:"站点副标题"`
	Mode            string `json:"mode,omitempty" enum:"local,remote" doc:"当前后端数据模式（local 或 remote），仅管理员登录后返回"`
	Version         string `json:"version,omitempty" doc:"程序构建版本，仅管理员登录后返回"`
}

// MetaOutput 包装元信息响应。
type MetaOutput struct {
	Body MetaBody
}

// LoginBody 描述登录请求体。
type LoginBody struct {
	Token      string `json:"token" minLength:"1" doc:"与服务端 LEARNINGWIKI_TOKEN 一致的静态访问密钥"`
	DeviceName string `json:"device_name,omitempty" maxLength:"64" doc:"可选自定义设备备注名（如“主力笔记本”）；留空时由 User-Agent 自动识别"`
}

// LoginInput 定义 POST /api/v1/auth/login 输入。
type LoginInput struct {
	Body LoginBody
}

// LoginResultBody 描述登录成功响应体。
type LoginResultBody struct {
	SessionID string `json:"session_id" doc:"本次登录创建的有状态设备会话 ID（ws_ 前缀）"`
	ExpiresAt string `json:"expires_at" format:"date-time" doc:"会话过期时间（RFC3339）"`
}

// LoginOutput 包装登录响应并下发 HttpOnly 会话 Cookie。
type LoginOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      LoginResultBody
}

// LogoutOutput 包装退出登录响应并清空 Cookie。
type LogoutOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
}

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

// LocalConfigBody 描述本机配置读取结果（不含明文 Token）。
type LocalConfigBody struct {
	Path            string        `json:"path" doc:"当前生效的 config.toml 绝对路径"`
	Config          config.Config `json:"config" doc:"脱敏后的配置内容（仅包含凭据环境变量名或文件路径）"`
	RestartRequired bool          `json:"restart_required,omitempty" doc:"保存后为 true，提示监听地址、存储路径等启动项需重启生效"`
}

// LocalConfigOutput 包装本机配置响应。
type LocalConfigOutput struct {
	Body LocalConfigBody
}

// SaveLocalConfigInput 定义本机配置写入请求。
type SaveLocalConfigInput struct {
	Body config.Config
}

// LocalDoctorOutput 包装本机健康检查结果。
type LocalDoctorOutput struct {
	Body DoctorResult
}

// LocalBackupBody 定义本机备份目标路径。
type LocalBackupBody struct {
	Path string `json:"path" minLength:"1" doc:"目标快照路径，文件已存在时拒绝覆盖"`
}

// LocalBackupInput 定义本机备份输入。
type LocalBackupInput struct {
	Body LocalBackupBody
}

// LocalBackupOutput 包装本机备份结果。
type LocalBackupOutput struct {
	Body LocalBackupBody
}

func (h *Handler) registerAuthAndAdminRoutes(publicGroup, adminGroup, localGroup huma.API) {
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

// handleLocalBootstrap 是仅本机回环模式挂载的浏览器一次性兑换跳转入口，不暴露在 OpenAPI 中。
func (h *Handler) handleLocalBootstrap(c *gin.Context) {
	now := h.now()
	code := strings.TrimSpace(c.Query("code"))
	if !h.bootstrap.consume(code, now) {
		abortGinProblem(c, &domain.Problem{
			Code:    "FORBIDDEN",
			Message: "一次性本地登录码无效或已过期",
			Hint:    "请重新运行 learningwiki web 获取新的登录链接。",
		})
		return
	}
	ai := authFromContext(c.Request.Context())
	ttl := time.Duration(ai.Settings.SessionTTLDays) * 24 * time.Hour
	rawToken, sess, err := h.state.CreateSession(c.Request.Context(), webstate.CreateSessionInput{
		TokenFP:    webstate.LocalTokenFingerprint,
		DeviceName: LocalDeviceName(ai.UserAgent),
		UserAgent:  ai.UserAgent,
		IP:         ai.IP,
		TTL:        ttl,
	}, now)
	if err != nil {
		h.logError(c.Request.Context(), "create local bootstrap session failed", err)
		abortGinProblem(c, err)
		return
	}
	h.recordAuthEvent(c.Request.Context(), webstate.AuthEvent{
		Event:     "login_ok",
		IP:        ai.IP,
		UserAgent: ai.UserAgent,
		SessionID: sess.ID,
		Detail:    "local bootstrap",
	}, now)
	cookie := h.buildSessionCookie(c.Request, rawToken, ttl)
	http.SetCookie(c.Writer, &cookie)
	c.Redirect(http.StatusFound, "/")
}

func (h *Handler) opMeta(ctx context.Context, _ *struct{}) (*MetaOutput, error) {
	ai := authFromContext(ctx)
	body := MetaBody{
		Authenticated:   ai.Authenticated,
		ReadOnly:        !ai.Authenticated && ai.Settings.AllowAnonymous,
		AllowAnonymous:  ai.Settings.AllowAnonymous,
		CanLogin:        h.opts.StaticToken != "",
		CanManageConfig: ai.Authenticated && h.opts.LocalMode && h.opts.LocalAdmin != nil,
		SiteTitle:       ai.Settings.SiteTitle,
		SiteSubtitle:    ai.Settings.SiteSubtitle,
	}
	if ai.Authenticated {
		body.Mode = h.opts.Mode
		body.Version = buildinfo.Version
	}
	return &MetaOutput{Body: body}, nil
}

func (h *Handler) opLogin(ctx context.Context, input *LoginInput) (*LoginOutput, error) {
	ai := authFromContext(ctx)
	now := h.now()
	if !h.loginLimiter.allow(ai.IP, now) {
		return nil, huma.ErrorWithHeaders(&ProblemError{
			status: http.StatusTooManyRequests,
			Problem: domain.Problem{
				Code:    "RATE_LIMITED",
				Message: "登录尝试过于频繁，请 1 分钟后再试",
			},
		}, http.Header{"Retry-After": {"60"}})
	}
	if h.opts.StaticToken == "" {
		return nil, h.toHumaError(ctx, &domain.Problem{
			Code:    "AUTH_NOT_CONFIGURED",
			Message: "当前服务未配置静态 Token，无法使用密码登录 Web 端",
			Hint:    "请在服务端配置 auth.token_env 或 auth.token_file。",
		})
	}
	if strings.TrimSpace(input.Body.Token) == "" {
		return nil, h.toHumaError(ctx, domain.Invalid("token", "请输入访问密钥"))
	}
	if subtle.ConstantTimeCompare([]byte(input.Body.Token), []byte(h.opts.StaticToken)) != 1 {
		h.recordAuthEvent(ctx, webstate.AuthEvent{
			Event:     "login_fail",
			IP:        ai.IP,
			UserAgent: ai.UserAgent,
			Detail:    "invalid token",
		}, now)
		return nil, h.toHumaError(ctx, &domain.Problem{
			Code:    "UNAUTHORIZED",
			Field:   "token",
			Message: "访问密钥不正确",
		})
	}

	deviceName := CleanDeviceName(input.Body.DeviceName)
	if deviceName == "" {
		deviceName = ParseDeviceName(ai.UserAgent)
	}
	ttl := time.Duration(ai.Settings.SessionTTLDays) * 24 * time.Hour
	rawToken, sess, err := h.state.CreateSession(ctx, webstate.CreateSessionInput{
		TokenFP:    webstate.TokenFingerprint(h.opts.StaticToken),
		DeviceName: deviceName,
		UserAgent:  ai.UserAgent,
		IP:         ai.IP,
		TTL:        ttl,
	}, now)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	h.recordAuthEvent(ctx, webstate.AuthEvent{
		Event:     "login_ok",
		IP:        ai.IP,
		UserAgent: ai.UserAgent,
		SessionID: sess.ID,
	}, now)
	return &LoginOutput{
		SetCookie: h.buildSessionCookie(requestFromContext(ctx), rawToken, ttl),
		Body: LoginResultBody{
			SessionID: sess.ID,
			ExpiresAt: sess.ExpiresAt,
		},
	}, nil
}

func (h *Handler) opLogout(ctx context.Context, _ *struct{}) (*LogoutOutput, error) {
	ai := authFromContext(ctx)
	if _, err := h.state.RevokeSession(ctx, ai.Session.ID); err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	h.recordAuthEvent(ctx, webstate.AuthEvent{
		Event:     "logout",
		IP:        ai.IP,
		UserAgent: ai.UserAgent,
		SessionID: ai.Session.ID,
	}, h.now())
	return &LogoutOutput{
		SetCookie: h.buildClearCookie(requestFromContext(ctx)),
	}, nil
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

func (h *Handler) opLocalGetConfig(ctx context.Context, _ *struct{}) (*LocalConfigOutput, error) {
	cfg, err := h.opts.LocalAdmin.LoadConfig()
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &LocalConfigOutput{
		Body: LocalConfigBody{
			Path:   h.opts.LocalAdmin.ConfigPath(),
			Config: cfg,
		},
	}, nil
}

func (h *Handler) opLocalSaveConfig(ctx context.Context, input *SaveLocalConfigInput) (*LocalConfigOutput, error) {
	ai := authFromContext(ctx)
	if err := h.opts.LocalAdmin.SaveConfig(input.Body); err != nil {
		return nil, h.toHumaError(ctx, domain.Invalid("config", err.Error()))
	}
	saved, err := h.opts.LocalAdmin.LoadConfig()
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	h.recordAuthEvent(ctx, webstate.AuthEvent{
		Event:     "settings_updated",
		IP:        ai.IP,
		UserAgent: ai.UserAgent,
		SessionID: ai.Session.ID,
		Detail:    "local config.toml updated",
	}, h.now())
	return &LocalConfigOutput{
		Body: LocalConfigBody{
			Path:            h.opts.LocalAdmin.ConfigPath(),
			Config:          saved,
			RestartRequired: true,
		},
	}, nil
}

func (h *Handler) opLocalDoctor(ctx context.Context, _ *struct{}) (*LocalDoctorOutput, error) {
	res, err := h.opts.LocalAdmin.Doctor(ctx)
	if err != nil {
		return nil, h.toHumaError(ctx, err)
	}
	return &LocalDoctorOutput{Body: res}, nil
}

func (h *Handler) opLocalBackup(ctx context.Context, input *LocalBackupInput) (*LocalBackupOutput, error) {
	target := strings.TrimSpace(input.Body.Path)
	if target == "" {
		return nil, h.toHumaError(ctx, domain.Invalid("path", "请指定备份目标文件路径"))
	}
	if err := h.opts.LocalAdmin.Backup(ctx, target); err != nil {
		return nil, h.toHumaError(ctx, domain.Invalid("path", err.Error()))
	}
	return &LocalBackupOutput{Body: LocalBackupBody{Path: target}}, nil
}
