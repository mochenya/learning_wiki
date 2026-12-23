BINDIR ?= $(HOME)/.local/bin
BINARY := learningwiki$(shell go env GOEXE)

.PHONY: build install test check fmt openapi dist clean help

build:
	@sh scripts/build.sh build

install: build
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

dist:
	@sh scripts/build.sh dist

clean:
	rm -f bin/learningwiki bin/learningwiki.exe dist/learningwiki_[0-9]*

help:
	@echo 'build   构建到 bin/（默认）'
	@echo 'install 构建并安装到 $(BINDIR)'
	@echo 'test    运行测试'
	@echo 'check   运行 go vet 和竞态测试（go test -race）'
	@echo 'fmt     格式化 Go 代码'
	@echo 'openapi 导出 Web API v1 的 OpenAPI 3.1 规范到 docs/openapi.json'
	@echo 'dist    从干净的发布标签构建到 dist/'
	@echo 'clean   删除本项目的构建产物'
