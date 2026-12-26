package transport

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"learningwiki/internal/buildinfo"
	"learningwiki/internal/config"
	"learningwiki/internal/httpx"
	"learningwiki/internal/logging"
)

// Handler 保护整个 /mcp，包括初始化和工具发现。无凭据时不接受请求。
func Handler(server *mcp.Server, token string) http.Handler {
	h, _ := NewHTTPHandler(context.Background(), server, HTTPOptions{StaticToken: token})
	return h
}

// NewHTTPHandler 构建 Streamable HTTP 入口；启用 OAuth 时公开 RFC 9728 元数据并支持与静态 Token 双轨鉴权。
func NewHTTPHandler(ctx context.Context, server *mcp.Server, opts HTTPOptions) (http.Handler, error) {
	var v *jwtVerifier
	if opts.OAuth.Enabled {
		var err error
		v, err = newJWTVerifier(ctx, opts.PublicURL, opts.OAuth, opts.HTTPClient, logging.EnsureContextHandler(opts.Logger).With("component", "oauth"), &OAuthProbe{})
		if err != nil {
			return nil, err
		}
	}
	return buildHTTPHandler(server, opts, v)
}

func buildHTTPHandler(server *mcp.Server, opts HTTPOptions, jwtv *jwtVerifier) (http.Handler, error) {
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

// ServeOptions 汇总常驻 HTTP 服务的可选 Web 入口、就绪检查与结构化日志器。
type ServeOptions struct {
	OAuthManager *OAuthManager
	WebHandler   http.Handler
	ReadyCheck   func(context.Context) error
	Logger       *slog.Logger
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
	options := HTTPOptions{
		StaticToken:    token,
		PublicURL:      c.Server.PublicURL,
		OAuth:          c.Auth.OAuth,
		WebHandler:     opts.WebHandler,
		ReadyCheck:     opts.ReadyCheck,
		TrustedProxies: proxies,
		Logger:         rootLogger,
	}
	var handler http.Handler
	if opts.OAuthManager != nil {
		err = opts.OAuthManager.Start(handlerCtx, server, options)
		handler = opts.OAuthManager
	} else {
		handler, err = NewHTTPHandler(handlerCtx, server, options)
	}
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", c.Server.Listen)
	if err != nil {
		return err
	}

	serverLogger.LogAttrs(ctx, slog.LevelInfo, "http server listening",
		slog.String("listen", ln.Addr().String()),
		slog.Bool("tls", c.Server.Cert != ""),
		slog.Bool("oauth_enabled", c.Auth.OAuth.Enabled),
		slog.Bool("web_enabled", opts.WebHandler != nil),
		slog.String("version", buildinfo.Version),
	)

	return httpx.Server{Handler: handler, Logger: serverLogger, Name: "http", Cert: c.Server.Cert, Key: c.Server.Key}.Serve(ctx, ln)
}
