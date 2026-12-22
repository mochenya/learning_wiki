#!/bin/sh
# 只在全部准备完成后安装，避免 curl 管道中途断开时执行不完整的步骤。
set -eu

fail() { printf '%s\n' "$*" >&2; exit 1; }

download() {
    curl -fsSL --proto '=https' --proto-redir '=https' --max-time 120 \
        --max-filesize "$3" -o "$2" "$1"
}

install_learningwiki() {
    case $(uname -s) in
        Linux) os=linux ;;
        Darwin) os=darwin ;;
        *) fail "仅支持 Linux 和 macOS" ;;
    esac
    case $(uname -m) in
        x86_64|amd64) arch=amd64 ;;
        arm64|aarch64) arch=arm64 ;;
        *) fail "仅支持 amd64 和 arm64" ;;
    esac
    base=https://github.com/mochenya/learning_wiki/releases
    dir=${LEARNINGWIKI_INSTALL_DIR:-"$HOME/.local/bin"}
    case "$dir" in /*) ;; *) fail "安装目录必须使用绝对路径" ;; esac
    mkdir -p "$dir"
    dir=$(cd "$dir" && pwd -P)
    dest=$dir/learningwiki
    marker=$dir/.learningwiki-install
    if [ -e "$dest" ] || [ -L "$dest" ]; then
        fail "$dest 已存在。请使用 learningwiki update 或另选安装目录。"
    fi

    requested=${LEARNINGWIKI_VERSION:-}
    manifest=$base/latest/download/checksums.txt
    number='(0|[1-9][0-9]*)'
    pattern="^$number\.$number\.$number(-rc\.$number)?$"
    if [ -n "$requested" ]; then
        requested=${requested#v}
        case "$requested" in *[!0-9.rc-]*) fail "无效版本号" ;; esac
        printf '%s\n' "$requested" | grep -Eq "$pattern" || fail "版本应为 X.Y.Z 或 X.Y.Z-rc.N"
        manifest=$base/download/v$requested/checksums.txt
    fi

    tmp=$(mktemp -d "$dir/.learningwiki-install.XXXXXXXX")
    trap 'rm -r "$tmp"' EXIT
    trap 'exit 1' HUP INT TERM
    download "$manifest" "$tmp/sums" 1048576
    # 从清单确定唯一版本，随后按固定标签下载。
    name=$(awk -v suffix="_${os}_${arch}[.]tar[.]gz$" '
        NF == 2 && $2 ~ /^learningwiki_/ && $2 ~ suffix { print $2; n++ }
        END { if (n != 1) exit 1 }' "$tmp/sums") || fail "缺少唯一的 $os/$arch 发布包"
    version=${name#learningwiki_}
    version=${version%_${os}_${arch}.tar.gz}
    case "$version" in *[!0-9.rc-]*) fail "无效的发布版本" ;; esac
    printf '%s\n' "$version" | grep -Eq "$pattern" || fail "无效的发布版本"
    if [ -n "$requested" ]; then
        [ "$requested" = "$version" ] || fail "版本不匹配"
    else
        case "$version" in *-*) fail "默认只安装稳定版" ;; esac
    fi
    printf '下载 Learning Wiki %s (%s/%s)\n' "$version" "$os" "$arch"
    download "$base/download/v$version/$name" "$tmp/archive" 67108864
    expected=$(awk -v file="$name" '$2 == file { print $1 }' "$tmp/sums")
    if command -v sha256sum >/dev/null 2>&1; then
        actual=$(sha256sum < "$tmp/archive")
    else
        actual=$(shasum -a 256 < "$tmp/archive")
    fi
    [ "${actual%% *}" = "$expected" ] || fail "SHA256 校验失败"
    [ "$(tar -tzf "$tmp/archive")" = learningwiki ] || fail "发布包内容异常"
    tar -xOzf "$tmp/archive" learningwiki > "$tmp/learningwiki"
    chmod 755 "$tmp/learningwiki"
    [ "$("$tmp/learningwiki" version --json)" = "\"$version\"" ] || fail "程序版本不匹配"

    # 用硬链接防止并发安装覆盖已有文件。允许卸载后复用同路径的安装记录。
    printf '%s\n' "$dest" > "$tmp/marker"
    if [ -L "$marker" ] || [ -d "$marker" ]; then fail "无效的安装记录"; fi
    if [ -e "$marker" ]; then
        cmp -s "$tmp/marker" "$marker" || fail "已有其他安装记录"
    else
        ln "$tmp/marker" "$marker"
    fi
    ln "$tmp/learningwiki" "$dest"
    printf '已安装 %s\n' "$dest"
    case ":${PATH:-}:" in
        *:"$dir":*) ;;
        *) printf '请将 %s 加入 PATH。\n' "$dir" ;;
    esac
}

install_learningwiki
