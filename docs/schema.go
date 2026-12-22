// Package docs 将发布的写入契约直接嵌入二进制。
package docs

import "embed"

// Schemas 同时用于入口校验和 MCP 工具注册。
//
//go:embed *.schema.json
var Schemas embed.FS
