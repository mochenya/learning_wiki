//go:build !linux && !darwin && !windows

package update

import "os"

func lockFile(*os.File) error { return os.ErrInvalid }
