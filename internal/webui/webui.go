// Package webui 嵌入前端静态构建产物；未构建前端时返回 nil 以便服务端回退占位页。
package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var embedded embed.FS

// FS 返回内嵌前端静态文件目录；若尚未构建出 index.html 则返回 nil。
func FS() fs.FS {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		return nil
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return nil
	}
	return sub
}
