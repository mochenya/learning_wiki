package update

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

const (
	executableExt  = ".exe"
	executableName = "learningwiki.exe"
	archiveExt     = ".zip"
)

func extract(dst io.Writer, data []byte) error { return extractZip(dst, data) }

func lockFile(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
}

// MoveFile 不覆盖目标，防止其他进程在切换期间创建的文件被误删。
func move(from, to string) error {
	src, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFile(src, dst)
}

func replaceFile(next, current string) error {
	dir := filepath.Dir(current)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	// 支持 POSIX 重命名语义的文件系统可直接替换正在使用的文件。
	if err = root.Rename(filepath.Base(next), filepath.Base(current)); err == nil {
		return nil
	}

	// 映像仍被占用时，先移走旧文件。安装锁覆盖整个切换过程。
	old := next + ".old"
	if err = move(current, old); err != nil {
		return fmt.Errorf("无法移动旧程序，请关闭其他 CLI 和 MCP 进程后重试: %w", err)
	}
	if err = move(next, current); err != nil {
		if restore := move(old, current); restore != nil {
			return fmt.Errorf("替换失败 (%v)，原程序仍在 %s，恢复失败: %w", err, old, restore)
		}
		return fmt.Errorf("替换失败，已恢复旧程序: %w", err)
	}
	cleanupOld(old)
	return nil
}

// 只允许清理本次更新随机命名的旧文件。长期运行的 MCP 可能继续占用它。
func cleanupOld(old string) {
	if os.Remove(old) == nil {
		return
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return
	}
	const script = `for ($i=0; $i -lt 30; $i++) { try { [IO.File]::Delete($env:LEARNINGWIKI_OLD_EXE); break } catch { Start-Sleep -Seconds 1 } }`
	cmd := exec.Command(filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "LEARNINGWIKI_OLD_EXE="+old)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}
