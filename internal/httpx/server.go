package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"learningwiki/internal/logging"
)

// Server 统一 HTTP 超时和关闭策略，Name 用于区分服务生命周期日志。
type Server struct {
	Name      string
	Handler   http.Handler
	Logger    *slog.Logger
	Cert, Key string
}

// Serve 接管监听器，上下文取消时为在途请求保留 10 秒关闭时间。
func (s Server) Serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{
		Handler:           s.Handler,
		ErrorLog:          logging.NewStdErrorLogger(s.Logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	done := make(chan error, 1)
	go func() {
		if s.Cert != "" {
			done <- srv.ServeTLS(ln, s.Cert, s.Key)
		} else {
			done <- srv.Serve(ln)
		}
	}()
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		s.Logger.LogAttrs(ctx, slog.LevelError, s.Name+" server exited", slog.String("error", err.Error()))
		return err
	case <-ctx.Done():
		s.Logger.LogAttrs(context.Background(), slog.LevelInfo, s.Name+" server shutting down")
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := srv.Shutdown(shutdown)
		if err != nil {
			s.Logger.LogAttrs(context.Background(), slog.LevelError, s.Name+" server shutdown failed", slog.String("error", err.Error()))
			return err
		}
		s.Logger.LogAttrs(context.Background(), slog.LevelInfo, s.Name+" server stopped")
		return nil
	}
}
