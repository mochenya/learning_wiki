//go:build ignore

// 离线导出 Web API v1 的 OpenAPI 3.1 规范到指定文件（默认 docs/openapi.json）。
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"learningwiki/internal/web"
)

func main() {
	outPath := "docs/openapi.json"
	if len(os.Args) > 1 && os.Args[1] != "" {
		outPath = os.Args[1]
	}
	spec, err := web.ExportOpenAPI(true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "export openapi: %v\n", err)
		os.Exit(1)
	}
	spec = append(spec, '\n')
	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(outPath, spec, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "write %s: %v\n", outPath, err)
		os.Exit(1)
	}
	fmt.Printf("exported %s (%d bytes)\n", outPath, len(spec))
}
