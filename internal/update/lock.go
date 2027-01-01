package update

import (
	"errors"
	"os"
	"path/filepath"
)

func installation(path string) (string, error) {
	unmanaged := errors.New("缺少匹配的安装记录，请通过原安装方式升级")
	marker := filepath.Join(filepath.Dir(path), ".learningwiki-install")
	info, err := os.Lstat(marker)
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(path)+1) {
		return "", unmanaged
	}
	data, err := os.ReadFile(marker)
	if err != nil || string(data) != path+"\n" {
		return "", unmanaged
	}
	return marker, nil
}

// 以安装标记作为锁，避免多个更新进程分别锁住替换前后的不同程序文件。
func lockInstall(path string) (*os.File, error) {
	marker, err := installation(path)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(marker)
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, errors.New("无法锁定安装记录，可能已有更新在进行")
	}
	return f, nil
}
