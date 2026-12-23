// Package logging 提供统一的 log/slog 构造、上下文 request_id 自动注入与脱敏辅助。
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
	// EnvLevel 覆盖配置文件中的运行日志最低级别（debug、info、warn、error）。
	EnvLevel = "LEARNINGWIKI_LOG_LEVEL"
	// EnvFormat 覆盖配置文件中的运行日志输出格式（json、text）。
	EnvFormat = "LEARNINGWIKI_LOG_FORMAT"
)

type requestIDKey struct{}

// Options 控制根 Logger 的最低级别、输出格式和源码位置开关。
type Options struct {
	Level     string
	Format    string
	AddSource bool
}

// Secret 包装敏感字符串，避免在 fmt 或 slog 输出中意外泄露明文凭据。
type Secret string

// String 实现 fmt.Stringer，始终返回脱敏占位符。
func (Secret) String() string { return "[REDACTED]" }

// LogValue 实现 slog.LogValuer，确保结构化日志中始终输出脱敏占位符。
func (Secret) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// ResolveOptions 合并配置文件与环境变量（环境变量优先）生成最终日志选项。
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

// ParseLevel 将配置字符串解析为 slog.Level；空值默认为 LevelInfo。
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

// NormalizeFormat 校验并规范化日志格式；空值默认为 json。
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

// New 创建写入指定流（默认 stderr）且带上下文 request_id 自动注入的 *slog.Logger。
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
	hOpts := &slog.HandlerOptions{
		Level:     level,
		AddSource: opts.AddSource,
	}
	var base slog.Handler
	if format == "text" {
		base = slog.NewTextHandler(w, hOpts)
	} else {
		base = slog.NewJSONHandler(w, hOpts)
	}
	return slog.New(ContextHandler{Handler: base}), nil
}

// DefaultStderr 创建默认写往 stderr、级别为 INFO 的 JSON Logger。
func DefaultStderr() *slog.Logger {
	logger, _ := New(os.Stderr, Options{})
	return logger
}

// Discard 返回静默丢弃所有日志的 Logger，适用于无需断言日志的单测。
func Discard() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

// EnsureContextHandler 确保 logger 已包装 ContextHandler，使 *Context 调用自动带出 request_id。
func EnsureContextHandler(logger *slog.Logger) *slog.Logger {
	if logger == nil {
		return DefaultStderr()
	}
	if _, ok := logger.Handler().(ContextHandler); ok {
		return logger
	}
	return slog.New(ContextHandler{Handler: logger.Handler()})
}

// NewStdErrorLogger 将 slog.Logger 桥接为标准库 *log.Logger，用于接管 http.Server.ErrorLog。
func NewStdErrorLogger(logger *slog.Logger) *log.Logger {
	if logger == nil {
		logger = DefaultStderr()
	}
	return slog.NewLogLogger(logger.Handler(), slog.LevelWarn)
}

// WithRequestID 将请求关联 ID 写入上下文。
func WithRequestID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestIDFromContext 从上下文读取请求关联 ID；不存在时返回空串。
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

// SanitizeRequestID 校验上游反代传入的 X-Request-Id，拒绝控制字符与异常长度以防日志注入。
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

// ContextHandler 包装 slog.Handler，自动把 ctx 中的 request_id 注入到顶层日志属性。
type ContextHandler struct {
	slog.Handler
	inGroup bool
}

// Enabled 将级别判定透传给内层 Handler。
func (h ContextHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.Handler.Enabled(ctx, level)
}

// Handle 在顶层记录中自动补充上下文里的 request_id（已显式存在时不重复追加）。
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

// WithAttrs 派生带固定属性的 Handler，并保持 ContextHandler 包装不丢失。
func (h ContextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	return ContextHandler{Handler: h.Handler.WithAttrs(attrs), inGroup: h.inGroup}
}

// WithGroup 派生分组 Handler，并标记分组状态以免污染分组内字段。
func (h ContextHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return ContextHandler{Handler: h.Handler.WithGroup(name), inGroup: true}
}
