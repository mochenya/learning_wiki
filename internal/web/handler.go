// Package web 提供面向浏览器的 Web API v1、有状态会话鉴权与静态页面托管。
package web

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"runtime/debug"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humagin"
	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"learningwiki/internal/app"
	"learningwiki/internal/buildinfo"
	"learningwiki/internal/config"
	"learningwiki/internal/domain"
	"learningwiki/internal/httpx"
	"learningwiki/internal/lifecycle"
	"learningwiki/internal/logging"
	"learningwiki/internal/transport"
	"learningwiki/internal/update"
	"learningwiki/internal/webstate"
)

type requestContextKey struct{}
type clientIPContextKey struct{}

func requestFromContext(ctx context.Context) *http.Request {
	r, _ := ctx.Value(requestContextKey{}).(*http.Request)
	return r
}

func clientIPFromContext(ctx context.Context) string {
	ip, _ := ctx.Value(clientIPContextKey{}).(string)
	return ip
}

// DoctorResult 描述本地模式下的健康检查结果。
type DoctorResult struct {
	OK      bool   `json:"ok" doc:"诊断检查是否通过"`
	Mode    string `json:"mode" enum:"local,remote" doc:"被检查的运行模式（local 或 remote）"`
	Message string `json:"message" doc:"诊断结论或失败原因"`
}

// LocalAdmin 仅在本机回环启动 learningwiki web 时注入，公网常驻模式必须为 nil。
type LocalAdmin interface {
	ConfigPath() string
	LoadConfig() (config.Config, error)
	SaveConfig(config.Config) error
	Doctor(ctx context.Context) (DoctorResult, error)
	Backup(ctx context.Context, dst string) error
}

// Options 定义 Web HTTP 入口的运行模式、鉴权、日志与安全边界。
type Options struct {
	Updates           *update.Manager
	Life              *lifecycle.Controller
	OAuthManager      *transport.OAuthManager
	Caller            app.Caller
	State             *webstate.Store
	Mode              string
	StaticToken       string
	PublicURL         string
	TrustedProxies    []netip.Prefix
	ForceSecureCookie bool
	LocalMode         bool
	LocalAdmin        LocalAdmin
	StaticFS          fs.FS
	Logger            *slog.Logger
	Now               func() time.Time
}

// Handler 封装基于 Gin + Huma v2 的 Web API v1、OpenAPI 文档与前端静态路由。
type Handler struct {
	opts         Options
	state        *webstate.Store
	router       *gin.Engine
	api          huma.API
	logger       *slog.Logger
	publicOrigin string
	bootstrap    bootstrapCode
	loginLimiter *ipLimiter
	anonLimiter  *ipLimiter
	now          func() time.Time
}

// NewHandler 构建基于 Gin + Huma v2 的完整 Web HTTP 入口，自动隔离本机与公网管理能力。
func NewHandler(opts Options) (*Handler, error) {
	if opts.Caller == nil {
		return nil, errors.New("web.Options.Caller 不能为空")
	}
	if opts.State == nil {
		return nil, errors.New("web.Options.State 不能为空")
	}
	var publicOrigin string
	if opts.PublicURL != "" {
		u, err := url.Parse(opts.PublicURL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, errors.New("web.Options.PublicURL 无效")
		}
		publicOrigin = u.Scheme + "://" + u.Host
		if strings.EqualFold(u.Scheme, "https") {
			opts.ForceSecureCookie = true
		}
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	logger := opts.Logger
	if logger == nil {
		logger = logging.DefaultStderr().With("component", "web")
	} else {
		logger = logging.EnsureContextHandler(logger)
	}

	router := gin.New()
	h := &Handler{
		opts:         opts,
		state:        opts.State,
		router:       router,
		logger:       logger,
		publicOrigin: publicOrigin,
		loginLimiter: newIPLimiter(rate.Every(12*time.Second), 5),
		anonLimiter:  newIPLimiter(rate.Limit(5), 30),
		now:          nowFn,
	}

	// 全局 Gin 中间件：请求 ID + 安全头 + 访问宽事件（最外层）→ panic 兜底（内层写 500，确保外层仍记宽事件）→ Origin 防护 → 会话解析 → 文档鉴权。
	router.Use(
		h.requestContextAndLogMiddleware(),
		h.recoveryMiddleware(),
		h.originMiddleware(),
		h.authContextMiddleware(),
		h.docsGuardMiddleware(),
	)

	h.api = humagin.New(router, newHumaConfig(buildinfo.Version))
	h.registerAPIRoutes(opts.LocalMode && opts.LocalAdmin != nil, true)

	if opts.LocalMode {
		router.GET("/auth/local", h.handleLocalBootstrap)
	}
	router.GET("/robots.txt", h.handleRobots)
	router.NoRoute(h.handleNoRoute)

	return h, nil
}

func (h *Handler) registerAPIRoutes(includeLocal, withAuth bool) {
	publicGroup := huma.NewGroup(h.api, "/api/v1")
	readGroup := huma.NewGroup(h.api, "/api/v1")
	writeGroup := huma.NewGroup(h.api, "/api/v1")
	adminGroup := huma.NewGroup(h.api, "/api/v1")
	if withAuth {
		readGroup.UseMiddleware(h.humaRequireRead)
		writeGroup.UseMiddleware(h.humaRequireWrite)
		adminGroup.UseMiddleware(h.humaRequireAdmin)
	}

	var localGroup huma.API
	if includeLocal {
		lg := huma.NewGroup(h.api, "/api/v1/local")
		if withAuth {
			lg.UseMiddleware(h.humaRequireAdmin)
		}
		localGroup = lg
	}

	h.registerWikiRoutes(readGroup, writeGroup)
	h.registerAuthAndAdminRoutes(publicGroup, adminGroup, localGroup)
}

// ServeHTTP 实现标准库 http.Handler，便于直接挂载到现有 HTTP 服务复用端口。
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.router.ServeHTTP(w, r)
}

// IssueBootstrapCode 为本机回环模式签发一次性短寿命登录码。
func (h *Handler) IssueBootstrapCode() (string, error) {
	if !h.opts.LocalMode {
		return "", errors.New("仅本机回环模式支持签发一次性登录码")
	}
	return h.bootstrap.issue(h.now())
}

func (h *Handler) toHumaError(ctx context.Context, err error) error {
	var p *domain.Problem
	if errors.As(err, &p) && p != nil && p.Code != "" {
		return &ProblemError{
			status:  problemHTTPStatus(p.Code),
			Problem: *p,
		}
	}
	h.logError(ctx, "web api internal error", err)
	return &ProblemError{
		status: http.StatusInternalServerError,
		Problem: domain.Problem{
			Code:    "INTERNAL_ERROR",
			Message: "请求未能完成",
			Hint:    "请稍后重试或检查服务端日志。",
		},
	}
}

func (h *Handler) logError(ctx context.Context, msg string, err error, extra ...slog.Attr) {
	attrs := make([]slog.Attr, 0, 1+len(extra))
	attrs = append(attrs, slog.String("error", err.Error()))
	attrs = append(attrs, extra...)
	h.logger.LogAttrs(ctx, slog.LevelError, msg, attrs...)
}

func (h *Handler) logWarn(ctx context.Context, msg string, err error, extra ...slog.Attr) {
	attrs := make([]slog.Attr, 0, 1+len(extra))
	if err != nil {
		attrs = append(attrs, slog.String("error", err.Error()))
	}
	attrs = append(attrs, extra...)
	h.logger.LogAttrs(ctx, slog.LevelWarn, msg, attrs...)
}

func (h *Handler) recoveryMiddleware() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, recovered any) {
		h.logger.LogAttrs(c.Request.Context(), slog.LevelError, "http handler panic recovered",
			slog.String("method", c.Request.Method),
			slog.String("path", c.Request.URL.Path),
			slog.String("panic", fmt.Sprint(recovered)),
			slog.String("stack", string(debug.Stack())),
		)
		abortGinProblem(c, &domain.Problem{
			Code:    "INTERNAL_ERROR",
			Message: "服务内部异常",
			Hint:    "请稍后重试或检查服务端 stderr 日志。",
		})
	})
}

func (h *Handler) requestContextAndLogMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := h.now()
		ip, trustedPeer := httpx.ClientIP(c.Request, h.opts.TrustedProxies)
		reqID := httpx.RequestID(c.Request, trustedPeer)
		c.Header("X-Request-Id", reqID)
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Referrer-Policy", "same-origin")
		c.Header("X-Frame-Options", "DENY")
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.Header("Cache-Control", "no-store")
		}

		ctx := logging.WithRequestID(c.Request.Context(), reqID)
		ctx = context.WithValue(ctx, requestContextKey{}, c.Request)
		ctx = context.WithValue(ctx, clientIPContextKey{}, ip)
		c.Request = c.Request.WithContext(ctx)

		c.Next()

		status := c.Writer.Status()
		ai := authFromContext(c.Request.Context())
		actor := "anonymous"
		sessionID := ""
		if ai.Authenticated {
			actor = "admin"
			sessionID = ai.Session.ID
		}
		durMs := h.now().Sub(start).Milliseconds()

		// 仅记录元数据与耗时，严禁打印 Cookie、Token、查询串凭据或学习正文。
		if strings.HasPrefix(c.Request.URL.Path, "/api/") || c.Request.URL.Path == "/auth/local" {
			level := slog.LevelInfo
			switch {
			case status >= http.StatusInternalServerError:
				level = slog.LevelError
			case status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusTooManyRequests:
				level = slog.LevelWarn
			}
			attrs := make([]slog.Attr, 0, 7)
			attrs = append(attrs,
				slog.String("method", c.Request.Method),
				slog.String("path", c.Request.URL.Path),
			)
			if route := c.FullPath(); route != "" {
				attrs = append(attrs, slog.String("route", route))
			}
			attrs = append(attrs,
				slog.Int("status", status),
				slog.Int64("duration_ms", durMs),
				slog.String("ip", ip),
				slog.String("actor", actor),
			)
			h.logger.LogAttrs(c.Request.Context(), level, "web request", attrs...)
		}

		if shouldLogAccess(c.Request.URL.Path, ai.Settings.AccessLogEnabled) {
			if err := h.state.RecordAccessLog(c.Request.Context(), webstate.AccessLog{
				IP:        ip,
				Actor:     actor,
				SessionID: sessionID,
				Method:    c.Request.Method,
				Path:      c.Request.URL.Path,
				Status:    status,
				UserAgent: c.Request.UserAgent(),
			}, ai.Settings.AccessLogRetentionDays, h.now()); err != nil {
				h.logWarn(c.Request.Context(), "record access log failed", err)
			}
		}
	}
}

func shouldLogAccess(p string, enabled bool) bool {
	if !enabled {
		return false
	}
	if !strings.HasPrefix(p, "/api/v1/") {
		return false
	}
	if p == "/api/v1/meta" || strings.HasPrefix(p, "/api/v1/web/logs/") {
		return false
	}
	return true
}

func (h *Handler) handleRobots(c *gin.Context) {
	ai := authFromContext(c.Request.Context())
	if ai.Settings.RobotsDisallow {
		c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte("User-agent: *\nDisallow: /\n"))
		return
	}
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte("User-agent: *\nAllow: /\n"))
}

func (h *Handler) handleNoRoute(c *gin.Context) {
	p := c.Request.URL.Path
	if strings.HasPrefix(p, "/api/") {
		abortGinProblem(c, &domain.Problem{Code: "NOT_FOUND", Message: "接口不存在"})
		return
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		abortGinProblem(c, &domain.Problem{Code: "NOT_FOUND", Message: "资源不存在"})
		return
	}
	if h.opts.StaticFS != nil {
		clean := strings.TrimPrefix(path.Clean("/"+p), "/")
		if clean != "" {
			if info, err := fs.Stat(h.opts.StaticFS, clean); err == nil && !info.IsDir() {
				// Vite 产出的 /assets/* 文件名包含内容哈希，可长期强缓存；其余入口文件禁止强缓存。
				if strings.HasPrefix(clean, "assets/") {
					c.Header("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					c.Header("Cache-Control", "no-cache")
				}
				http.FileServerFS(h.opts.StaticFS).ServeHTTP(c.Writer, c.Request)
				return
			}
		}
		if data, err := fs.ReadFile(h.opts.StaticFS, "index.html"); err == nil {
			c.Header("Content-Type", "text/html; charset=utf-8")
			c.Header("Cache-Control", "no-cache")
			c.Status(http.StatusOK)
			if c.Request.Method == http.MethodGet {
				_, _ = c.Writer.Write(data)
			}
			return
		}
	}
	ai := authFromContext(c.Request.Context())
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Status(http.StatusOK)
	if c.Request.Method == http.MethodHead {
		return
	}
	title := html.EscapeString(ai.Settings.SiteTitle)
	subtitle := html.EscapeString(ai.Settings.SiteSubtitle)
	_, _ = fmt.Fprintf(c.Writer, `<!doctype html>
<html lang="zh-CN">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title></head>
<body style="font-family:system-ui,-apple-system,sans-serif;max-width:640px;margin:4rem auto;padding:0 1.25rem;line-height:1.6;">
<h1>%s</h1>
<p>%s</p>
<p>Web API v1 已就绪，当前二进制未内嵌前端构建产物（可通过 <code>make build-all</code> 构建完整版）。可访问 <a href="/api/v1/meta">/api/v1/meta</a> 或登录后查看 <a href="/docs">/docs</a>。</p>
</body>
</html>
`, title, title, subtitle)
}
