#!/usr/bin/env bash
set -euo pipefail

# 校验触发标签与 build.sh 选中的标签一致，防止同一提交有多个标签时误标版本。
tag=${1:?请提供发布标签}
if [[ $(git describe --tags --match 'v[0-9]*' --exact-match HEAD) != "$tag" ]]; then
    echo "触发标签与 HEAD 的版本不一致" >&2
    exit 1
fi

# 每次使用独立目录，避免旧版本或部分构建成功的包混进产物。
mkdir -p dist
if [[ -e dist/packages ]]; then
    echo "dist/packages 已存在，请先移走已有产物" >&2
    exit 1
fi
tmp=$(mktemp -d dist/.package.XXXXXXXX)
trap 'rm -r "$tmp"' EXIT
mkdir "$tmp/packages"
for os in linux darwin windows; do
    for arch in amd64 arm64; do
        GOOS=$os GOARCH=$arch make dist
        name="learningwiki_${tag#v}_${os}_${arch}"
        if [[ $os == windows ]]; then
            cp "dist/$name.exe" "$tmp/learningwiki.exe"
            zip -qj "$tmp/packages/$name.zip" "$tmp/learningwiki.exe"
        else
            cp "dist/$name" "$tmp/learningwiki"
            tar -czf "$tmp/packages/$name.tar.gz" -C "$tmp" learningwiki
        fi
    done
done
(cd "$tmp/packages" && sha256sum *.tar.gz *.zip > checksums.txt)
mv "$tmp/packages" dist/packages
