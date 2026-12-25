BINDIR ?= $(HOME)/.local/bin
BINARY := learningwiki$(shell go env GOEXE)

GO_DIRS := cmd docs internal scripts
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
GOVULNCHECK ?= go run golang.org/x/vuln/cmd/govulncheck@v1.11.0
FUZZTIME ?= 10s

.PHONY: build build-all install test check fmt fmt-check mod-check lint vet test-race bench fuzz vuln
.PHONY: contract-check openapi web-api web-api-check web-check web-build web-e2e dist clean help

build:
	@sh scripts/build.sh build

build-all: web-build build

install: build-all
	install -d "$(BINDIR)"
	install -m 755 "bin/$(BINARY)" "$(BINDIR)/$(BINARY)"

test:
	go test ./...

check: fmt-check mod-check lint vet test-race

fmt:
	gofmt -w $(GO_DIRS)

fmt-check:
	@files="$$(gofmt -l $(GO_DIRS))" || exit 1; \
	if [ -n "$$files" ]; then printf '请运行 make fmt\n%s\n' "$$files"; exit 1; fi

mod-check:
	go mod tidy -diff

lint:
	$(GOLANGCI_LINT) run ./...

vet:
	go vet ./...

test-race:
	go test -race ./...

bench:
	go test ./internal/app -run '^$$' -bench '^BenchmarkWiki$$' -benchmem -benchtime=300ms

fuzz:
	go test ./internal/domain -run '^$$' -fuzz '^FuzzExpressionHistory$$' -fuzztime=$(FUZZTIME) -parallel=4

vuln:
	$(GOVULNCHECK) ./...

contract-check: web-api-check
	go test ./internal/app ./internal/cli ./internal/web -run 'Contract|Entrypoints|OpenAPISync'

openapi:
	go run scripts/export-openapi.go

web-api:
	pnpm --dir web run gen:api

web-api-check:
	pnpm --dir web run gen:api --check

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
	@echo 'check     检查 Go 格式、模块、静态分析、go vet 和竞态测试'
	@echo 'lint      运行固定版本的 golangci-lint'
	@echo 'bench     基准测试 1000 和 10000 条会话的五个用例'
	@echo 'fuzz      模糊测试表达历史，可用 FUZZTIME 调整时长'
	@echo 'vuln      联网运行 govulncheck'
	@echo 'contract-check  校验写入 Schema、CLI、MCP、OpenAPI 与前端生成类型'
	@echo 'fmt       格式化 Go 代码'
	@echo 'openapi   导出 Web API v1 的 OpenAPI 3.1 规范到 docs/openapi.json'
	@echo 'web-api   根据 docs/openapi.json 生成 web/src/api/schema.d.ts'
	@echo 'web-api-check   只读检查前端生成类型是否同步'
	@echo 'web-check 运行前端格式化校验、Oxlint、tsc 类型检查和 Vitest'
	@echo 'web-build 构建前端静态产物并同步到 internal/webui/dist'
	@echo 'web-e2e   构建完整程序并运行 Chromium 端到端测试'
	@echo 'dist      构建前端并从干净发布标签打包到 dist/'
	@echo 'clean     删除构建产物（保留发布包与 .gitkeep）'
