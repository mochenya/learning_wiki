// Package update 负责 CLI 与常驻 Web/MCP 服务的官方发布包校验、自更新与重启协调，不访问配置或数据库。
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"learningwiki/internal/buildinfo"
)

const releases = "https://github.com/mochenya/learning_wiki/releases"

var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$`)

func valid(v string) bool {
	return versionPattern.MatchString(v) && semver.IsValid("v"+v)
}

// Result 描述运行更新前的版本、目标和本次操作结果。
type Result struct {
	Current     string `json:"current"`
	Target      string `json:"target"`
	Available   bool   `json:"available"`
	Updated     bool   `json:"updated"`
	Development bool   `json:"development,omitempty"`
}

type updater struct {
	client              *http.Client
	base, current, path string
	progress            func(string, int64, int64)
	expected            string
}

type progressWriter func([]byte) (int, error)

func (w progressWriter) Write(p []byte) (int, error) { return w(p) }

func (u updater) report(phase string, n, total int64) {
	if u.progress != nil {
		u.progress(phase, n, total)
	}
}

// Run 在 check 模式只下载清单。target 为空时选择最新稳定版。
func Run(ctx context.Context, target string, check bool) (Result, error) {
	u, err := newUpdater()
	if err != nil {
		return Result{}, err
	}
	return u.run(ctx, target, check)
}

func newUpdater() (updater, error) {
	path, err := os.Executable()
	if err != nil {
		return updater{}, err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return updater{}, err
	}
	client := &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) > 5 {
			return errors.New("拒绝不安全或过多的下载重定向")
		}
		return nil
	}}
	return updater{client: client, base: releases, current: buildinfo.Version, path: path}, nil
}

func (u updater) run(ctx context.Context, target string, check bool) (Result, error) {
	r := Result{Current: u.current}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		return r, errors.New("自更新仅支持 Linux、macOS 和 Windows")
	}
	if target != "" && !valid(strings.TrimPrefix(target, "v")) {
		return r, errors.New("目标版本应为 X.Y.Z 或 X.Y.Z-rc.N")
	}
	target = strings.TrimPrefix(target, "v")
	if !valid(u.current) && !check {
		return r, errors.New("开发版本不能自更新，请从源码重新构建或使用独立目录安装发布版")
	}
	manifest := "/latest/download/checksums.txt"
	if target != "" {
		if valid(u.current) && semver.Compare("v"+target, "v"+u.current) < 0 {
			return r, errors.New("不支持降级")
		}
		manifest = "/download/v" + target + "/checksums.txt"
	}
	data, err := u.download(ctx, manifest, 1<<20)
	if err != nil {
		return r, err
	}
	a, err := parseManifest(string(data), target)
	if err != nil {
		return r, err
	}
	if u.expected != "" && u.expected != a.version {
		return r, errors.New("最新版本已变化，请重新检查")
	}
	r.Target = a.version
	if !valid(u.current) {
		r.Development = true
		return r, nil
	}
	r.Available = semver.Compare("v"+a.version, "v"+u.current) > 0
	if check || !r.Available {
		return r, nil
	}
	if filepath.Base(u.path) != executableName {
		return r, errors.New("仅支持更新安装脚本管理的 learningwiki")
	}
	lock, err := lockInstall(u.path)
	if err != nil {
		return r, err
	}
	defer func() { _ = lock.Close() }()
	u.report("downloading", 0, 0)
	archive, err := u.download(ctx, "/download/v"+a.version+"/"+a.name, 64<<20)
	if err != nil {
		return r, err
	}
	u.report("verifying", 0, 0)
	if sha256.Sum256(archive) != a.sum {
		return r, errors.New("发布包 SHA256 校验失败")
	}
	u.report("installing", 0, 0)
	if err := u.replace(ctx, archive, a.version); err != nil {
		return r, err
	}
	r.Updated = true
	return r, nil
}

type asset struct {
	version, name string
	sum           [sha256.Size]byte
}

// 从同一份清单确定版本和校验和，避免 latest 在两次下载之间变化。
func parseManifest(data, target string) (asset, error) {
	suffix := "_" + runtime.GOOS + "_" + runtime.GOARCH + archiveExt
	var a asset
	for _, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if len(f) != 2 || !strings.HasPrefix(f[1], "learningwiki_") || !strings.HasSuffix(f[1], suffix) {
			continue
		}
		v := strings.TrimSuffix(strings.TrimPrefix(f[1], "learningwiki_"), suffix)
		sum, err := hex.DecodeString(f[0])
		if a.name != "" || !valid(v) || (target != "" && v != target) || (target == "" && strings.Contains(v, "-")) || err != nil || len(sum) != sha256.Size {
			return asset{}, errors.New("发布清单无效或版本不匹配")
		}
		a.version, a.name = v, f[1]
		copy(a.sum[:], sum)
	}
	if a.name == "" {
		return a, fmt.Errorf("发布清单缺少 %s/%s 安装包", runtime.GOOS, runtime.GOARCH)
	}
	return a, nil
}

func (u updater) download(ctx context.Context, path string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.base+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := u.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("下载 %s 失败: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载 %s 失败: %s", path, resp.Status)
	}
	reader := io.LimitReader(resp.Body, limit+1)
	if u.progress != nil && strings.HasSuffix(path, archiveExt) {
		var n int64
		reader = io.TeeReader(reader, progressWriter(func(p []byte) (int, error) {
			n += int64(len(p))
			u.report("downloading", n, resp.ContentLength)
			return len(p), nil
		}))
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("发布文件过大")
	}
	return data, nil
}
