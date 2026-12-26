// Package audit 定义跨传输层共享的运行审计事件，不包含学习正文。
package audit

import "context"

// MCPCall 描述一次 MCP 工具调用的脱敏运行元数据。
type MCPCall struct {
	Tool            string
	Transport       string
	ClientName      string
	ClientVersion   string
	MCPSessionID    string
	RequestID       string
	IP              string
	AuthMethod      string
	Status          string
	ProblemCode     string
	DurationMS      int64
	Action          string
	TargetID        string
	CreatedConcepts []string
}

// MCPCallRecorder 接收已完成的 MCP 调用记录。记录失败不应阻断主业务调用。
type MCPCallRecorder interface {
	RecordMCPCall(context.Context, MCPCall) error
}
