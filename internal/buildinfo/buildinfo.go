// Package buildinfo 提供 CLI、MCP、Web 与自更新共享的构建标识。
package buildinfo

import "runtime"

// Version、Commit 与 BuildTime 由构建时注入，直接 go build 时保留默认值。
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildTime string
)

// BuildInfo 描述当前进程，独立于磁盘上待重启的版本。
type BuildInfo struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildTime string `json:"build_time,omitempty"`
	GoVersion string `json:"go_version"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

// Current 返回当前进程的构建与运行环境信息。
func Current() BuildInfo {
	return BuildInfo{
		Version:   Version,
		Commit:    Commit,
		BuildTime: BuildTime,
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
}
