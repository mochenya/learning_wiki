BINDIR ?= $(HOME)/.local/bin
BINARY := learningwiki$(shell go env GOEXE)

.PHONY: build install test check fmt dist clean help

build:
	@sh scripts/build.sh build

install: build
	install -d "$(BINDIR)"
	install -m 755 "bin/$(BINARY)" "$(BINDIR)/$(BINARY)"

test:
	go test ./...

check:
	go vet ./...
	go test ./...

fmt:
	go fmt ./...

dist:
	@sh scripts/build.sh dist

clean:
	rm -f bin/learningwiki bin/learningwiki.exe dist/learningwiki_[0-9]*

help:
	@echo 'build   构建到 bin/（默认）'
	@echo 'install 构建并安装到 $(BINDIR)'
	@echo 'test    运行测试'
	@echo 'check   运行 go vet 和测试'
	@echo 'fmt     格式化 Go 代码'
	@echo 'dist    从干净的发布标签构建到 dist/'
	@echo 'clean   删除本项目的构建产物'
