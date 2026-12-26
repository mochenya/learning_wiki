package transport

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"learningwiki/internal/httpx"
	"learningwiki/internal/logging"
)

type mcpRequestMetaKey struct{}

// mcpRequestMeta 在单次 /mcp 请求内收集鉴权方式与拒绝原因，供出口宽事件统一输出。
type mcpRequestMeta struct {
	authMethod   string
	rejectReason string
	transport    string
	ip           string
}

func mcpRequestMetaFromContext(ctx context.Context) *mcpRequestMeta {
	meta, _ := ctx.Value(mcpRequestMetaKey{}).(*mcpRequestMeta)
	return meta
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
		ip, trustedPeer := httpx.ClientIP(r, trusted)
		reqID := httpx.RequestID(r, trustedPeer)
		w.Header().Set("X-Request-Id", reqID)

		meta := &mcpRequestMeta{transport: "streamable_http", ip: ip}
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
