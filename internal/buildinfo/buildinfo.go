// Package buildinfo 提供 CLI 与 MCP 共享的构建标识。
package buildinfo

// Version 和 Commit 由 Make 构建时注入，直接 go build 时保留默认值。
var (
	Version = "dev"
	Commit  = "unknown"
)
