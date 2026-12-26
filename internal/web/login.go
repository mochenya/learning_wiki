package web

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"

	"learningwiki/internal/buildinfo"
	"learningwiki/internal/domain"
	"learningwiki/internal/webstate"
)

// MetaBody 描述 GET /api/v1/meta 返回的站点能力与登录态声明。
type MetaBody struct {
	Authenticated   bool   `json:"authenticated" doc:"当前请求是否已通过管理员会话 Cookie 鉴权"`
	ReadOnly        bool   `json:"read_only" doc:"为 true 表示处于匿名只读态（未登录且已开启匿名访问）"`
	AllowAnonymous  bool   `json:"allow_anonymous" doc:"站点当前是否允许匿名只读访问"`
	CanLogin        bool   `json:"can_login" doc:"服务端是否已配置静态密钥以支持 POST /api/v1/auth/login"`
	CanManageOAuth  bool   `json:"can_manage_oauth" doc:"已登录且允许管理常驻 MCP 服务的 OAuth 配置"`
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
		CanManageOAuth:  ai.Authenticated && h.opts.OAuthManager != nil && h.opts.StaticToken != "",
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
