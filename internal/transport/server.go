// Package transport 在 MCP 协议与共享业务用例之间转换请求和结果。
package transport

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"learningwiki/internal/app"
	"learningwiki/internal/buildinfo"
	"learningwiki/internal/config"
	"learningwiki/internal/domain"
	"learningwiki/internal/logging"
)

type mcpRequestMetaKey struct{}

// mcpRequestMeta 在单次 /mcp 请求内收集鉴权方式与拒绝原因，供出口宽事件统一输出。
type mcpRequestMeta struct {
	authMethod   string
	rejectReason string
}

func setMCPAuthMethod(ctx context.Context, method string) {
	if meta, ok := ctx.Value(mcpRequestMetaKey{}).(*mcpRequestMeta); ok && meta != nil {
		meta.authMethod = method
	}
}

func setMCPRejectReason(ctx context.Context, reason string) {
	if meta, ok := ctx.Value(mcpRequestMetaKey{}).(*mcpRequestMeta); ok && meta != nil && meta.rejectReason == "" {
		meta.rejectReason = reason
	}
}

// Server 注册共享业务工具，管理命令仅在本地 CLI 可用。
// 未传入日志器时仅将未预期的内部错误写入 stderr，避免干扰 stdio 协议输出。
func Server(service *app.Service) *mcp.Server {
	return ServerWithLogger(service, nil)
}

// ServerWithLogger 注册共享业务工具并接入结构化日志（严禁打印工具入参或学习正文）。
func ServerWithLogger(service *app.Service, logger *slog.Logger) *mcp.Server {
	if logger == nil {
		logger = slog.New(logging.ContextHandler{
			Handler: slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}),
		})
	} else {
		logger = logging.EnsureContextHandler(logger)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "learningwiki", Version: buildinfo.Version}, &mcp.ServerOptions{Instructions: "Call get_context once per learning topic. Preserve the user's original reasoning. Preview before saving. Read full sessions before patching."})
	for _, tool := range service.Tools() {
		server.AddTool(&mcp.Tool{Name: tool.Name, Description: tool.Description, InputSchema: tool.Schema,
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: !tool.Write, IdempotentHint: tool.Name != "upsert_session", OpenWorldHint: new(false), DestructiveHint: new(tool.Write)}},
			func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				start := time.Now()
				args := req.Params.Arguments
				if len(args) == 0 {
					args = []byte("{}")
				}
				value, err := service.Call(ctx, tool.Name, args, false)
				durMs := time.Since(start).Milliseconds()
				if err != nil {
					var problem *domain.Problem
					if !errors.As(err, &problem) {
						logger.LogAttrs(ctx, slog.LevelError, "mcp tool internal error",
							slog.String("tool", tool.Name),
							slog.Int64("duration_ms", durMs),
							slog.String("error", err.Error()),
						)
						problem = &domain.Problem{Code: "INTERNAL_ERROR", Message: "请求未能完成", Hint: "写入失败后请先查询结果。"}
					} else {
						logger.LogAttrs(ctx, slog.LevelDebug, "mcp tool rejected",
							slog.String("tool", tool.Name),
							slog.Int64("duration_ms", durMs),
							slog.String("problem_code", problem.Code),
						)
					}
					value = problem
				} else {
					logger.LogAttrs(ctx, slog.LevelInfo, "mcp tool call",
						slog.String("tool", tool.Name),
						slog.Int64("duration_ms", durMs),
					)
				}
				raw, e := json.Marshal(value)
				if e != nil {
					logger.LogAttrs(ctx, slog.LevelError, "mcp tool marshal failed",
						slog.String("tool", tool.Name),
						slog.String("error", e.Error()),
					)
					return nil, e
				}
				return &mcp.CallToolResult{StructuredContent: json.RawMessage(raw), Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}, IsError: err != nil}, nil
			})
	}
	return server
}

// Handler 保护整个 /mcp，包括初始化和工具发现。无凭据时不接受请求。
func Handler(server *mcp.Server, token string) http.Handler {
	h, _ := NewHTTPHandler(context.Background(), server, HTTPOptions{StaticToken: token})
	return h
}

// NewHTTPHandler 构建 Streamable HTTP 入口；启用 OAuth 时公开 RFC 9728 元数据并支持与静态 Token 双轨鉴权。
func NewHTTPHandler(ctx context.Context, server *mcp.Server, opts HTTPOptions) (http.Handler, error) {
	rootLogger := logging.EnsureContextHandler(opts.Logger)
	mcpLogger := rootLogger.With("component", "mcp")
	healthLogger := rootLogger.With("component", "health")

	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	mux := http.NewServeMux()
	registerHealthRoutes(mux, opts.ReadyCheck, healthLogger)

	var publicOrigin string
	if opts.PublicURL != "" {
		u, err := url.Parse(opts.PublicURL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, errors.New("server.public_url 无效")
		}
		publicOrigin = u.Scheme + "://" + u.Host
	}

	if !opts.OAuth.Enabled {
		staticProtected := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if opts.StaticToken == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+opts.StaticToken)) != 1 {
				if r.Header.Get("Authorization") == "" {
					setMCPRejectReason(r.Context(), "missing_authorization")
				} else {
					setMCPRejectReason(r.Context(), "invalid_static_token")
				}
				w.Header().Set("WWW-Authenticate", "Bearer")
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			setMCPAuthMethod(r.Context(), "static_token")
			mcpHandler.ServeHTTP(w, r)
		})
		mux.Handle("/mcp", mcpAccessLogMiddleware(mcpLogger, opts.TrustedProxies, originGuard(publicOrigin, staticProtected)))
		if opts.WebHandler != nil {
			mux.Handle("/", opts.WebHandler)
		}
		return mux, nil
	}

	metadataURL, metadataPath, publicOrigin, err := protectedResourceMetadataInfo(opts.PublicURL)
	if err != nil {
		return nil, err
	}
	jwtv, err := newJWTVerifier(ctx, opts.PublicURL, opts.OAuth, opts.HTTPClient, rootLogger.With("component", "oauth"))
	if err != nil {
		return nil, err
	}

	prm := &oauthex.ProtectedResourceMetadata{
		Resource:               opts.PublicURL,
		AuthorizationServers:   []string{opts.OAuth.Issuer},
		ScopesSupported:        opts.OAuth.RequiredScopes,
		BearerMethodsSupported: []string{"header"},
	}
	prmHandler := auth.ProtectedResourceMetadataHandler(prm)
	// 同时挂根路径与路径后缀，兼容严格 RFC 9728 客户端和回退根路径的客户端；
	// 不限制 HTTP 方法前缀，以保留 ProtectedResourceMetadataHandler 内置的 OPTIONS CORS 预检响应。
	seen := map[string]struct{}{}
	for _, p := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp", metadataPath} {
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		mux.Handle(p, prmHandler)
	}

	verifier := newDualVerifier(opts.StaticToken, opts.OAuth.RequiredScopes, jwtv)
	protected := auth.RequireBearerToken(verifier, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: metadataURL,
		Scopes:              opts.OAuth.RequiredScopes,
		ClockSkew:           oauthClockSkew,
	})(mcpHandler)
	mux.Handle("/mcp", mcpAccessLogMiddleware(mcpLogger, opts.TrustedProxies, originGuard(publicOrigin, protected)))
	if opts.WebHandler != nil {
		mux.Handle("/", opts.WebHandler)
	}
	return mux, nil
}

func originGuard(publicOrigin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		origins := r.Header.Values("Origin")
		if r.Host == "" {
			setMCPRejectReason(r.Context(), "missing_host")
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if len(origins) > 1 {
			setMCPRejectReason(r.Context(), "multiple_origins")
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if len(origins) == 1 {
			allowed := strings.EqualFold(origins[0], scheme+"://"+r.Host) ||
				(publicOrigin != "" && strings.EqualFold(origins[0], publicOrigin))
			if !allowed {
				setMCPRejectReason(r.Context(), "disallowed_origin")
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (sr *statusRecorder) WriteHeader(code int) {
	if sr.wroteHeader {
		return
	}
	sr.status = code
	sr.wroteHeader = true
	sr.ResponseWriter.WriteHeader(code)
}

func (sr *statusRecorder) Write(p []byte) (int, error) {
	if !sr.wroteHeader {
		sr.WriteHeader(http.StatusOK)
	}
	return sr.ResponseWriter.Write(p)
}

// Flush 透传流式刷新能力，避免干扰 Streamable HTTP 响应。
func (sr *statusRecorder) Flush() {
	if f, ok := sr.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap 暴露底层 ResponseWriter，保持 http.NewResponseController 兼容。
func (sr *statusRecorder) Unwrap() http.ResponseWriter {
	return sr.ResponseWriter
}

func mcpAccessLogMiddleware(logger *slog.Logger, trusted []netip.Prefix, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ip, trustedPeer := clientIPAndTrusted(r, trusted)

		reqID := ""
		if trustedPeer {
			if candidate, ok := logging.SanitizeRequestID(r.Header.Get("X-Request-Id")); ok {
				reqID = candidate
			}
		}
		if reqID == "" {
			reqID = logging.NewRequestID()
		}
		w.Header().Set("X-Request-Id", reqID)

		meta := &mcpRequestMeta{}
		ctx := logging.WithRequestID(r.Context(), reqID)
		ctx = context.WithValue(ctx, mcpRequestMetaKey{}, meta)

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r.WithContext(ctx))

		status := rec.status
		level := slog.LevelInfo
		switch {
		case status >= http.StatusInternalServerError:
			level = slog.LevelError
		case status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusTooManyRequests:
			level = slog.LevelWarn
		}

		// 仅记录元信息与分类原因，严禁输出 Authorization 头或请求正文。
		attrs := make([]slog.Attr, 0, 8)
		attrs = append(attrs,
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", status),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			slog.String("ip", ip),
		)
		if meta.authMethod != "" {
			attrs = append(attrs, slog.String("auth_method", meta.authMethod))
		}
		if meta.rejectReason != "" {
			attrs = append(attrs, slog.String("reason", meta.rejectReason))
		}
		logger.LogAttrs(ctx, level, "mcp request", attrs...)
	})
}

func clientIPAndTrusted(r *http.Request, trusted []netip.Prefix) (string, bool) {
	peerHost, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peerHost = strings.TrimSpace(r.RemoteAddr)
	}
	peerHost = strings.Trim(peerHost, "[]")
	peerIP, err := netip.ParseAddr(peerHost)
	if err != nil {
		return peerHost, false
	}
	peerIP = peerIP.Unmap()
	if !isTrustedIP(peerIP, trusted) {
		return peerIP.String(), false
	}
	if raw := strings.TrimSpace(r.Header.Get("X-Real-IP")); raw != "" {
		if ip, err := netip.ParseAddr(strings.Trim(raw, "[]")); err == nil {
			return ip.Unmap().String(), true
		}
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := strings.Trim(strings.TrimSpace(parts[i]), "[]")
			ip, err := netip.ParseAddr(candidate)
			if err != nil {
				break
			}
			ip = ip.Unmap()
			if !isTrustedIP(ip, trusted) {
				return ip.String(), true
			}
		}
	}
	return peerIP.String(), true
}

func isTrustedIP(ip netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

const readyCheckTimeout = 2 * time.Second

func writeHealthJSON(w http.ResponseWriter, r *http.Request, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

// registerHealthRoutes 在最外层 mux 挂载无鉴权探针，绕开 /mcp 鉴权与 Web 中间件。
func registerHealthRoutes(mux *http.ServeMux, readyCheck func(context.Context) error, logger *slog.Logger) {
	okBody := []byte(`{"status":"ok"}`)
	unavailableBody := []byte(`{"status":"unavailable"}`)

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeHealthJSON(w, r, http.StatusOK, okBody)
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if readyCheck != nil {
			ctx, cancel := context.WithTimeout(r.Context(), readyCheckTimeout)
			defer cancel()
			if err := readyCheck(ctx); err != nil {
				logger.LogAttrs(ctx, slog.LevelError, "readiness check failed", slog.String("error", err.Error()))
				writeHealthJSON(w, r, http.StatusServiceUnavailable, unavailableBody)
				return
			}
		}
		writeHealthJSON(w, r, http.StatusOK, okBody)
	})
}

// ServeOptions 汇总常驻 HTTP 服务的可选 Web 入口、就绪检查与结构化日志器。
type ServeOptions struct {
	WebHandler http.Handler
	ReadyCheck func(context.Context) error
	Logger     *slog.Logger
}

// ServeHTTP 校验配置后启动常驻服务，取消上下文时等待在途请求结束。
func ServeHTTP(ctx context.Context, c config.Config, server *mcp.Server) error {
	return ServeHTTPWithOptions(ctx, c, server, ServeOptions{})
}

// ServeHTTPWithWeb 在同一端口启动 MCP HTTP 服务并按需挂载 Web 入口与就绪探针。
func ServeHTTPWithWeb(ctx context.Context, c config.Config, server *mcp.Server, webHandler http.Handler, readyCheck func(context.Context) error) error {
	return ServeHTTPWithOptions(ctx, c, server, ServeOptions{
		WebHandler: webHandler,
		ReadyCheck: readyCheck,
	})
}

// ServeHTTPWithOptions 校验配置后启动常驻 HTTP 服务，记录启停生命周期并接管底层 Server.ErrorLog。
func ServeHTTPWithOptions(ctx context.Context, c config.Config, server *mcp.Server, opts ServeOptions) error {
	if err := c.CheckListener(); err != nil {
		return err
	}
	if err := c.CheckOAuth(); err != nil {
		return err
	}
	proxies, err := c.ParseTrustedProxies()
	if err != nil {
		return err
	}
	token, err := c.OptionalToken()
	if err != nil {
		return err
	}
	rootLogger := logging.EnsureContextHandler(opts.Logger)
	serverLogger := rootLogger.With("component", "http_server")

	handlerCtx, cancelHandler := context.WithCancel(ctx)
	defer cancelHandler()
	handler, err := NewHTTPHandler(handlerCtx, server, HTTPOptions{
		StaticToken:    token,
		PublicURL:      c.Server.PublicURL,
		OAuth:          c.Auth.OAuth,
		WebHandler:     opts.WebHandler,
		ReadyCheck:     opts.ReadyCheck,
		TrustedProxies: proxies,
		Logger:         rootLogger,
	})
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", c.Server.Listen)
	if err != nil {
		return err
	}
	defer ln.Close()

	h := &http.Server{
		Handler:           handler,
		ErrorLog:          logging.NewStdErrorLogger(serverLogger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	serverLogger.LogAttrs(ctx, slog.LevelInfo, "http server listening",
		slog.String("listen", ln.Addr().String()),
		slog.Bool("tls", c.Server.Cert != ""),
		slog.Bool("oauth_enabled", c.Auth.OAuth.Enabled),
		slog.Bool("web_enabled", opts.WebHandler != nil),
		slog.String("version", buildinfo.Version),
	)

	done := make(chan error, 1)
	go func() {
		if c.Server.Cert != "" {
			done <- h.ServeTLS(ln, c.Server.Cert, c.Server.Key)
		} else {
			done <- h.Serve(ln)
		}
	}()
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		serverLogger.LogAttrs(ctx, slog.LevelError, "http server exited", slog.String("error", err.Error()))
		return err
	case <-ctx.Done():
		serverLogger.LogAttrs(context.Background(), slog.LevelInfo, "http server shutting down")
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := h.Shutdown(shutdown)
		if err != nil {
			serverLogger.LogAttrs(context.Background(), slog.LevelError, "http server shutdown failed", slog.String("error", err.Error()))
			return err
		}
		serverLogger.LogAttrs(context.Background(), slog.LevelInfo, "http server stopped")
		return nil
	}
}
