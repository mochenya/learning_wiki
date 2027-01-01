package lifecycle

import (
	"os"
	"os/exec"
)

// 旧服务已释放监听端口和数据库，直接启动新进程即可。
func restart(path string, args []string) error {
	cmd := exec.Command(path, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
