package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"learningwiki/internal/domain"
	"learningwiki/internal/httpx"
	"learningwiki/internal/webstate"
)

const (
	sessionCookieName = "lw_session"
	touchInterval     = 5 * time.Minute
	bootstrapTTL      = 60 * time.Second
)

type authContextKey struct{}

type authState struct {
	Authenticated bool
	Session       webstate.WebSession
	IP            string
	UserAgent     string
	Settings      webstate.Settings
}

func authFromContext(ctx context.Context) authState {
	v, _ := ctx.Value(authContextKey{}).(authState)
	return v
}

type bootstrapCode struct {
	mu        sync.Mutex
	code      string
	expiresAt time.Time
	used      bool
}

func (b *bootstrapCode) issue(now time.Time) (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	code := base64.RawURLEncoding.EncodeToString(buf[:])
	b.mu.Lock()
	b.code = code
	b.expiresAt = now.Add(bootstrapTTL)
	b.used = false
	b.mu.Unlock()
	return code, nil
}

func (b *bootstrapCode) consume(candidate string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.used || b.code == "" || !now.Before(b.expiresAt) {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(candidate), []byte(b.code)) != 1 {
		return false
	}
	b.used = true
	b.code = ""
	return true
}

type ipLimiter struct {
	mu      sync.Mutex
	entries map[string]*limiterEntry
	limit   rate.Limit
	burst   int
}

type limiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

func newIPLimiter(limit rate.Limit, burst int) *ipLimiter {
	return &ipLimiter{
		entries: map[string]*limiterEntry{},
		limit:   limit,
		burst:   burst,
	}
}

func (l *ipLimiter) allow(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) > 1024 {
		cutoff := now.Add(-10 * time.Minute)
		for k, e := range l.entries {
			if e.lastSeen.Before(cutoff) {
				delete(l.entries, k)
			}
		}
	}
	e, ok := l.entries[ip]
	if !ok {
		e = &limiterEntry{limiter: rate.NewLimiter(l.limit, l.burst)}
		l.entries[ip] = e
	}
	e.lastSeen = now
	return e.limiter.AllowN(now, 1)
}

func (h *Handler) validFingerprints() []string {
	var fps []string
	if h.opts.StaticToken != "" {
		fps = append(fps, webstate.TokenFingerprint(h.opts.StaticToken))
	}
	if h.opts.LocalMode {
		fps = append(fps, webstate.LocalTokenFingerprint)
	}
	return fps
}

func (h *Handler) isSecureCookie(r *http.Request) bool {
	return h.opts.ForceSecureCookie || (r != nil && r.TLS != nil)
}

func (h *Handler) buildSessionCookie(r *http.Request, rawToken string, ttl time.Duration) http.Cookie {
	maxAge := int(ttl.Seconds())
	if maxAge < 1 {
		maxAge = 86400
	}
	return http.Cookie{
		Name:     sessionCookieName,
		Value:    rawToken,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.isSecureCookie(r),
		SameSite: http.SameSiteLaxMode,
	}
}

func (h *Handler) buildClearCookie(r *http.Request) http.Cookie {
	return http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.isSecureCookie(r),
		SameSite: http.SameSiteLaxMode,
	}
}

func (h *Handler) checkOriginAndHost(r *http.Request) error {
	if r.Host == "" {
		return &domain.Problem{Code: "FORBIDDEN", Message: "缺少 Host 请求头", Hint: "请通过同源地址访问。"}
	}
	origins := r.Header.Values("Origin")
	if len(origins) > 1 {
		return &domain.Problem{Code: "FORBIDDEN", Message: "拒绝包含多个 Origin 的请求"}
	}
	if len(origins) == 1 {
		scheme := "http"
		if h.isSecureCookie(r) {
			scheme = "https"
		}
		allowed := strings.EqualFold(origins[0], scheme+"://"+r.Host) ||
			(strings.EqualFold(origins[0], "http://"+r.Host) && !h.opts.ForceSecureCookie) ||
			(h.publicOrigin != "" && strings.EqualFold(origins[0], h.publicOrigin))
		if !allowed {
			return &domain.Problem{Code: "FORBIDDEN", Message: "拒绝跨源请求", Hint: "请从允许的同源地址发起请求。"}
		}
		return nil
	}
	// 无 Origin 头时，对写操作额外检查 Sec-Fetch-Site 防止跨站表单提交。
	if isWriteMethod(r.Method) {
		if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" && sfs != "same-origin" && sfs != "none" {
			return &domain.Problem{Code: "FORBIDDEN", Message: "拒绝跨站写请求"}
		}
	}
	return nil
}

func isWriteMethod(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

func (h *Handler) originMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := h.checkOriginAndHost(c.Request); err != nil {
			abortGinProblem(c, err)
			return
		}
		c.Next()
	}
}

func (h *Handler) authContextMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		now := h.now()
		settings, err := h.state.GetSettings(c.Request.Context())
		if err != nil {
			h.logError(c.Request.Context(), "load web settings failed", err)
			abortGinProblem(c, err)
			return
		}
		ip, _ := httpx.ClientIP(c.Request, h.opts.TrustedProxies)
		state := authState{
			IP:        ip,
			UserAgent: c.Request.UserAgent(),
			Settings:  settings,
		}
		if cookie, err := c.Request.Cookie(sessionCookieName); err == nil && strings.TrimSpace(cookie.Value) != "" {
			sess, ok, lookupErr := h.state.LookupSession(c.Request.Context(), cookie.Value, h.validFingerprints(), now)
			if lookupErr != nil {
				h.logError(c.Request.Context(), "lookup web session failed", lookupErr)
				abortGinProblem(c, lookupErr)
				return
			}
			if ok {
				state.Authenticated = true
				state.Session = sess
				if touchErr := h.state.TouchSession(c.Request.Context(), sess, state.IP, now, touchInterval); touchErr != nil {
					h.logWarn(c.Request.Context(), "touch web session failed", touchErr)
				}
			} else {
				clearCookie := h.buildClearCookie(c.Request)
				http.SetCookie(c.Writer, &clearCookie)
			}
		}
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), authContextKey{}, state))
		c.Next()
	}
}

func (h *Handler) docsGuardMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		p := c.Request.URL.Path
		if !isDocsPath(p) {
			c.Next()
			return
		}
		ai := authFromContext(c.Request.Context())
		if h.opts.LocalMode || ai.Authenticated {
			c.Next()
			return
		}
		abortGinProblem(c, &domain.Problem{
			Code:    "UNAUTHORIZED",
			Message: "需要登录后查看 OpenAPI 文档",
			Hint:    "请先登录，或在本机模式访问 /docs 与 /openapi.json。",
		})
	}
}

func isDocsPath(p string) bool {
	return p == "/docs" || strings.HasPrefix(p, "/openapi") || strings.HasPrefix(p, "/schemas/")
}

// Huma 组级权限中间件：按路由组统一执行只读、写入与管理员边界。
func (h *Handler) humaRequireRead(ctx huma.Context, next func(huma.Context)) {
	ai := authFromContext(ctx.Context())
	if ai.Authenticated {
		next(ctx)
		return
	}
	if !ai.Settings.AllowAnonymous {
		writeHumaProblem(h.api, ctx, &domain.Problem{
			Code:    "UNAUTHORIZED",
			Message: "需要登录后访问",
			Hint:    "请调用 POST /api/v1/auth/login 登录，或在设置中开启匿名只读。",
		})
		return
	}
	if !h.anonLimiter.allow(ai.IP, h.now()) {
		ctx.SetHeader("Retry-After", "5")
		writeHumaProblem(h.api, ctx, &domain.Problem{
			Code:    "RATE_LIMITED",
			Message: "请求过于频繁，请稍后重试",
		})
		return
	}
	next(ctx)
}

func (h *Handler) humaRequireWrite(ctx huma.Context, next func(huma.Context)) {
	ai := authFromContext(ctx.Context())
	if ai.Authenticated {
		next(ctx)
		return
	}
	if ai.Settings.AllowAnonymous {
		writeHumaProblem(h.api, ctx, &domain.Problem{
			Code:    "READ_ONLY",
			Message: "当前为匿名只读模式，禁止写入",
			Hint:    "请输入密钥登录后再执行修改操作。",
		})
		return
	}
	writeHumaProblem(h.api, ctx, &domain.Problem{
		Code:    "UNAUTHORIZED",
		Message: "需要登录后才能执行写入操作",
		Hint:    "请先调用 POST /api/v1/auth/login 登录。",
	})
}

func (h *Handler) humaRequireAdmin(ctx huma.Context, next func(huma.Context)) {
	ai := authFromContext(ctx.Context())
	if ai.Authenticated {
		next(ctx)
		return
	}
	writeHumaProblem(h.api, ctx, &domain.Problem{
		Code:    "UNAUTHORIZED",
		Message: "需要管理员登录后访问",
		Hint:    "请先调用 POST /api/v1/auth/login 登录。",
	})
}
