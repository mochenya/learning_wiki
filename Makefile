BINDIR ?= $(HOME)/.local/bin
BINARY := learningwiki$(shell go env GOEXE)

.PHONY: build build-all install test check fmt openapi web-api web-check web-build web-e2e dist clean help

build:
	@sh scripts/build.sh build

build-all: web-build build

install: build-all
	install -d "$(BINDIR)"
	install -m 755 "bin/$(BINARY)" "$(BINDIR)/$(BINARY)"

test:
	go test ./...

check:
	go vet ./...
	go test -race ./...

fmt:
	go fmt ./...

openapi:
	go run scripts/export-openapi.go

web-api:
	pnpm --dir web run gen:api

web-check:
	pnpm --dir web run check

web-e2e: build-all
	pnpm --dir web run e2e

web-build:
	pnpm --dir web run build
	find internal/webui/dist -mindepth 1 ! -name '.gitkeep' -delete
	cp -R web/dist/. internal/webui/dist/

dist: web-build
	@sh scripts/build.sh dist

clean:
	rm -f bin/learningwiki bin/learningwiki.exe dist/learningwiki_[0-9]*
	rm -rf web/dist
	find internal/webui/dist -mindepth 1 ! -name '.gitkeep' -delete

help:
	@echo 'build     构建 Go 程序到 bin/（若已执行 web-build 会自动内嵌前端）'
	@echo 'build-all 构建前端并内嵌生成完整单二进制'
	@echo 'install   构建完整单二进制并安装到 $(BINDIR)'
	@echo 'test      运行 Go 测试'
	@echo 'check     运行 go vet 和竞态测试（go test -race）'
	@echo 'fmt       格式化 Go 代码'
	@echo 'openapi   导出 Web API v1 的 OpenAPI 3.1 规范到 docs/openapi.json'
	@echo 'web-api   根据 docs/openapi.json 生成 web/src/api/schema.d.ts'
	@echo 'web-check 运行前端格式化校验、Oxlint、tsc 类型检查和 Vitest'
	@echo 'web-build 构建前端静态产物并同步到 internal/webui/dist'
	@echo 'web-e2e   构建完整程序并运行 Chromium 端到端测试'
	@echo 'dist      构建前端并从干净发布标签打包到 dist/'
	@echo 'clean     删除构建产物（保留发布包与 .gitkeep）'
