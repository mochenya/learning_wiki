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
	"learningwiki/internal/audit"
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
	return ServerWithLoggerAndRecorder(service, logger, nil)
}

// ServerWithLoggerAndRecorder 注册共享业务工具，并在提供记录器时保存脱敏的 MCP 调用元数据。
func ServerWithLoggerAndRecorder(service *app.Service, logger *slog.Logger, recorder audit.MCPCallRecorder) *mcp.Server {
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
				event := audit.MCPCall{
					Tool:       tool.Name,
					Transport:  "stdio",
					RequestID:  logging.RequestIDFromContext(ctx),
					Status:     "success",
					DurationMS: durMs,
				}
				if meta := mcpRequestMetaFromContext(ctx); meta != nil {
					event.Transport = meta.transport
					event.IP = meta.ip
					event.AuthMethod = meta.authMethod
				}
				if info := req.ClientInfo(); info != nil {
					event.ClientName = info.Name
					event.ClientVersion = info.Version
				}
				if session := req.GetSession(); session != nil {
					event.MCPSessionID = session.ID()
				}
				if err != nil {
					var problem *domain.Problem
					if !errors.As(err, &problem) {
						event.Status = "internal_error"
						logger.LogAttrs(ctx, slog.LevelError, "mcp tool internal error",
							slog.String("tool", tool.Name),
							slog.Int64("duration_ms", durMs),
							slog.String("error", err.Error()),
						)
						problem = &domain.Problem{Code: "INTERNAL_ERROR", Message: "请求未能完成", Hint: "写入失败后请先查询结果。"}
					} else {
						event.Status = "business_error"
						event.ProblemCode = problem.Code
						logger.LogAttrs(ctx, slog.LevelDebug, "mcp tool rejected",
							slog.String("tool", tool.Name),
							slog.Int64("duration_ms", durMs),
							slog.String("problem_code", problem.Code),
						)
					}
					value = problem
				} else {
					event.Action, event.TargetID, event.CreatedConcepts = mcpChangeSummary(value)
					logger.LogAttrs(ctx, slog.LevelInfo, "mcp tool call",
						slog.String("tool", tool.Name),
						slog.Int64("duration_ms", durMs),
					)
				}
				if recorder != nil {
					if recordErr := recorder.RecordMCPCall(ctx, event); recordErr != nil {
						logger.LogAttrs(ctx, slog.LevelWarn, "record mcp tool call failed",
							slog.String("tool", tool.Name),
							slog.String("error", recordErr.Error()),
						)
					}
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

func mcpChangeSummary(value any) (action, targetID string, createdConcepts []string) {
	switch result := value.(type) {
	case app.SessionResult:
		return result.Action, result.ID, result.Created
	case app.ConceptBatchResult:
		for _, item := range result.Results {
			if item.Action == "created" {
				createdConcepts = append(createdConcepts, item.ID)
			}
		}
		if len(result.Results) == 1 {
			return result.Results[0].Action, result.Results[0].ID, createdConcepts
		}
	}
	return "", "", createdConcepts
}
