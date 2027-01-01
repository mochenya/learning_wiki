#!/bin/sh
set -eu

version=dev
commit=unknown
release=false
# 只接受 vX.Y.Z 和 vX.Y.Z-rc.N，避免把任意标签内容传给链接器。
number='(0|[1-9][0-9]*)'
tag="v$number\.$number\.$number(-rc\.$number)?"

if [ -e .git ] && command -v git >/dev/null && git rev-parse --verify HEAD >/dev/null 2>&1; then
	commit=$(git rev-parse --short HEAD)
	version="dev-g$commit"
	desc=$(git describe --tags --match 'v[0-9]*' 2>/dev/null || true)
	if printf '%s\n' "$desc" | grep -Eq "^$tag$"; then
		version=${desc#v}
		release=true
	elif printf '%s\n' "$desc" | grep -Eq "^$tag-[0-9]+-g[0-9a-f]+$"; then
		version=${desc#v}
	fi
	# git describe --dirty 不包括未跟踪文件。
	changes=$(git status --porcelain --untracked-files=normal)
	if [ -n "$changes" ]; then
		version="$version-dirty"
		release=false
	fi
fi

if [ "$1" = verify-tag ]; then
	if [ "$release" != true ] || [ "v$version" != "$2" ]; then
		echo "触发标签必须与干净工作区的 vX.Y.Z 或 vX.Y.Z-rc.N 标签一致" >&2
		exit 1
	fi
	exit 0
fi

pkg=learningwiki/internal/buildinfo
flags="-X $pkg.Version=$version -X $pkg.Commit=$commit -X $pkg.BuildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
out="bin/learningwiki$(go env GOEXE)"
if [ "$1" = dist ]; then
	if [ "$release" != true ]; then
		echo '发布构建需要干净的工作区，且 HEAD 必须位于 vX.Y.Z 或 vX.Y.Z-rc.N 标签。' >&2
		exit 1
	fi
	out="dist/learningwiki_${version}_$(go env GOOS)_$(go env GOARCH)$(go env GOEXE)"
	flags="$flags -s -w"
fi

CGO_ENABLED=0 go build -trimpath -ldflags "$flags" -o "$out" ./cmd/learningwiki
printf '%s (%s)\n' "$out" "$version"
