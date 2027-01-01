// Package buildinfo 提供 CLI 与 MCP 共享的构建标识。
package buildinfo

import "runtime"

// Version 和 Commit 由 Make 构建时注入，直接 go build 时保留默认值。
var (
	Version = "dev"
	Commit  = "unknown"
)

// BuildTime 为构建时注入的 UTC 时间，直接 go build 时留空。
var BuildTime string

// BuildInfo 描述当前进程，独立于磁盘上待重启的版本。
type BuildInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildTime string `json:"build_time,omitempty"`
	GoVersion string `json:"go_version"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

func Current() BuildInfo {
	return BuildInfo{Version, Commit, BuildTime, runtime.Version(), runtime.GOOS, runtime.GOARCH}
}
