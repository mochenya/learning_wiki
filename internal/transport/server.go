// Package transport 在 MCP 协议与共享业务用例之间转换请求和结果。
package transport

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"learningwiki/internal/app"
	"learningwiki/internal/buildinfo"
	"learningwiki/internal/domain"
	"learningwiki/internal/logging"
)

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
