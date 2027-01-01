//go:build !windows

package lifecycle

import (
	"os"
	"syscall"
)

func restart(path string, args []string) error {
	return syscall.Exec(path, append([]string{path}, args...), os.Environ())
}
