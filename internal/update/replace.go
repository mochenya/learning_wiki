package update

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func installedVersion(ctx context.Context, path string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "version", "--json").Output()
	var v string
	if err != nil || json.Unmarshal(out, &v) != nil || !valid(v) {
		return ""
	}
	return v
}

func verify(ctx context.Context, path, version string) error {
	if installedVersion(ctx, path) != version {
		return fmt.Errorf("程序无法运行或版本不匹配，预期 %s", version)
	}
	return nil
}

func (u updater) replace(ctx context.Context, data []byte, version string) error {
	f, err := os.CreateTemp(filepath.Dir(u.path), ".learningwiki-new-*"+executableExt)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	err = extract(f, data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Chmod(f.Name(), 0755); err != nil {
		return err
	}
	if err = verify(ctx, f.Name(), version); err != nil {
		return err
	}
	// 进程启动后，另一次更新可能已在本次获取锁之前完成。
	if err = verify(ctx, u.path, u.current); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return replaceFile(f.Name(), u.path)
}
