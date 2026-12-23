// Package transport 在 MCP 协议与共享业务用例之间转换请求和结果。
package transport

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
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
)

// Server 注册共享业务工具，管理命令仅在本地 CLI 可用。
func Server(service *app.Service) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "learningwiki", Version: buildinfo.Version}, &mcp.ServerOptions{Instructions: "Call get_context once per learning topic. Preserve the user's original reasoning. Preview before saving. Read full sessions before patching."})
	for _, tool := range service.Tools() {
		server.AddTool(&mcp.Tool{Name: tool.Name, Description: tool.Description, InputSchema: tool.Schema,
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: !tool.Write, IdempotentHint: tool.Name != "upsert_session", OpenWorldHint: new(false), DestructiveHint: new(tool.Write)}},
			func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				args := req.Params.Arguments
				if len(args) == 0 {
					args = []byte("{}")
				}
				value, err := service.Call(ctx, tool.Name, args, false)
				if err != nil {
					var problem *domain.Problem
					if !errors.As(err, &problem) {
						problem = &domain.Problem{Code: "INTERNAL_ERROR", Message: "请求未能完成", Hint: "写入失败后请先查询结果。"}
					}
					value = problem
				}
				raw, e := json.Marshal(value)
				if e != nil {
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
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	mux := http.NewServeMux()
	registerHealthRoutes(mux, opts.ReadyCheck)

	var publicOrigin string
	if opts.PublicURL != "" {
		u, err := url.Parse(opts.PublicURL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, errors.New("server.public_url 无效")
		}
		publicOrigin = u.Scheme + "://" + u.Host
	}

	if !opts.OAuth.Enabled {
		mux.Handle("/mcp", originGuard(publicOrigin, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if opts.StaticToken == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+opts.StaticToken)) != 1 {
				w.Header().Set("WWW-Authenticate", "Bearer")
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			mcpHandler.ServeHTTP(w, r)
		})))
		if opts.WebHandler != nil {
			mux.Handle("/", opts.WebHandler)
		}
		return mux, nil
	}

	metadataURL, metadataPath, publicOrigin, err := protectedResourceMetadataInfo(opts.PublicURL)
	if err != nil {
		return nil, err
	}
	jwtv, err := newJWTVerifier(ctx, opts.PublicURL, opts.OAuth, opts.HTTPClient)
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
	mux.Handle("/mcp", originGuard(publicOrigin, protected))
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
		if r.Host == "" || len(origins) > 1 {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if len(origins) == 1 {
			allowed := strings.EqualFold(origins[0], scheme+"://"+r.Host) ||
				(publicOrigin != "" && strings.EqualFold(origins[0], publicOrigin))
			if !allowed {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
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
func registerHealthRoutes(mux *http.ServeMux, readyCheck func(context.Context) error) {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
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
				logger.ErrorContext(ctx, "readiness check failed", "error", err.Error())
				writeHealthJSON(w, r, http.StatusServiceUnavailable, unavailableBody)
				return
			}
		}
		writeHealthJSON(w, r, http.StatusOK, okBody)
	})
}

// ServeHTTP 校验配置后启动常驻服务，取消上下文时等待在途请求结束。
func ServeHTTP(ctx context.Context, c config.Config, server *mcp.Server) error {
	return ServeHTTPWithWeb(ctx, c, server, nil, nil)
}

// ServeHTTPWithWeb 在同一端口启动 MCP HTTP 服务并按需挂载 Web 入口与就绪探针。
func ServeHTTPWithWeb(ctx context.Context, c config.Config, server *mcp.Server, webHandler http.Handler, readyCheck func(context.Context) error) error {
	if err := c.CheckListener(); err != nil {
		return err
	}
	if err := c.CheckOAuth(); err != nil {
		return err
	}
	token, err := c.OptionalToken()
	if err != nil {
		return err
	}
	handlerCtx, cancelHandler := context.WithCancel(ctx)
	defer cancelHandler()
	handler, err := NewHTTPHandler(handlerCtx, server, HTTPOptions{
		StaticToken: token,
		PublicURL:   c.Server.PublicURL,
		OAuth:       c.Auth.OAuth,
		WebHandler:  webHandler,
		ReadyCheck:  readyCheck,
	})
	if err != nil {
		return err
	}
	h := &http.Server{Addr: c.Server.Listen, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: time.Minute}
	done := make(chan error, 1)
	go func() {
		if c.Server.Cert != "" {
			done <- h.ListenAndServeTLS(c.Server.Cert, c.Server.Key)
		} else {
			done <- h.ListenAndServe()
		}
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return h.Shutdown(shutdown)
	}
}
