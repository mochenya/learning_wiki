package transport

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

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
