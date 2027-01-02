// Package logging 提供统一的 log/slog 构造与上下文 request_id 自动注入。
package logging

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"strings"
)

const (
	// EnvLevel 覆盖配置中的日志最低级别（debug、info、warn、error）。
	EnvLevel = "LEARNINGWIKI_LOG_LEVEL"
	// EnvFormat 覆盖配置中的日志输出格式（json、text）。
	EnvFormat = "LEARNINGWIKI_LOG_FORMAT"
)

type requestIDKey struct{}

// Options 控制根 Logger 的最低级别与输出格式。
type Options struct {
	Level  string
	Format string
}

// ResolveOptions 合并配置与环境变量（环境变量优先）。
func ResolveOptions(cfgLevel, cfgFormat string) Options {
	level := strings.TrimSpace(cfgLevel)
	if env := strings.TrimSpace(os.Getenv(EnvLevel)); env != "" {
		level = env
	}
	format := strings.TrimSpace(cfgFormat)
	if env := strings.TrimSpace(os.Getenv(EnvFormat)); env != "" {
		format = env
	}
	return Options{
		Level:  level,
		Format: format,
	}
}

// ParseLevel 解析日志级别，空值默认 LevelInfo。
func ParseLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("无效的日志级别 %q，可选值：debug、info、warn、error", raw)
	}
}

// NormalizeFormat 校验并规范化日志格式，空值默认 json。
func NormalizeFormat(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "json":
		return "json", nil
	case "text":
		return "text", nil
	default:
		return "", fmt.Errorf("无效的日志格式 %q，可选值：json、text", raw)
	}
}

// New 创建带上下文 request_id 注入的 *slog.Logger，w 为 nil 时写往 stderr。
func New(w io.Writer, opts Options) (*slog.Logger, error) {
	if w == nil {
		w = os.Stderr
	}
	level, err := ParseLevel(opts.Level)
	if err != nil {
		return nil, err
	}
	format, err := NormalizeFormat(opts.Format)
	if err != nil {
		return nil, err
	}
	hOpts := &slog.HandlerOptions{Level: level}
	var base slog.Handler
	if format == "text" {
		base = slog.NewTextHandler(w, hOpts)
	} else {
		base = slog.NewJSONHandler(w, hOpts)
	}
	return slog.New(ContextHandler{Handler: base}), nil
}

// DefaultStderr 返回写往 stderr 的默认 INFO/JSON Logger。
func DefaultStderr() *slog.Logger {
	logger, _ := New(os.Stderr, Options{})
	return logger
}

// EnsureContextHandler 确保 logger 包装了 ContextHandler，nil 时回退到 DefaultStderr。
func EnsureContextHandler(logger *slog.Logger) *slog.Logger {
	if logger == nil {
		return DefaultStderr()
	}
	if _, ok := logger.Handler().(ContextHandler); ok {
		return logger
	}
	return slog.New(ContextHandler{Handler: logger.Handler()})
}

// NewStdErrorLogger 将 slog.Logger 桥接为 *log.Logger，用于接管 http.Server.ErrorLog。
func NewStdErrorLogger(logger *slog.Logger) *log.Logger {
	if logger == nil {
		logger = DefaultStderr()
	}
	return slog.NewLogLogger(logger.Handler(), slog.LevelWarn)
}

// WithRequestID 将非空请求 ID 写入上下文。
func WithRequestID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestIDFromContext 读取上下文中的请求 ID，不存在时返回空串。
func RequestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// NewRequestID 生成 12 位小写十六进制随机请求 ID。
func NewRequestID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// SanitizeRequestID 校验上游反代传入的 X-Request-Id，拒绝非法字符与异常长度。
func SanitizeRequestID(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if len(s) < 8 || len(s) > 64 {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.'
		if !ok {
			return "", false
		}
	}
	return s, true
}

// ContextHandler 包装 slog.Handler，自动将 ctx 中的 request_id 注入顶层日志属性。
type ContextHandler struct {
	slog.Handler
	inGroup bool
}

// Handle 在顶层日志记录中补充 ctx 里的 request_id（已显式存在时不重复追加）。
func (h ContextHandler) Handle(ctx context.Context, r slog.Record) error {
	if !h.inGroup {
		if reqID := RequestIDFromContext(ctx); reqID != "" {
			hasReqID := false
			r.Attrs(func(a slog.Attr) bool {
				if a.Key == "request_id" {
					hasReqID = true
					return false
				}
				return true
			})
			if !hasReqID {
				r = r.Clone()
				r.AddAttrs(slog.String("request_id", reqID))
			}
		}
	}
	return h.Handler.Handle(ctx, r)
}

// WithAttrs 派生带固定属性的 Handler，并保持 ContextHandler 包装。
func (h ContextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	return ContextHandler{Handler: h.Handler.WithAttrs(attrs), inGroup: h.inGroup}
}

// WithGroup 派生分组 Handler，分组内不再注入顶层 request_id。
func (h ContextHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return ContextHandler{Handler: h.Handler.WithGroup(name), inGroup: true}
}
