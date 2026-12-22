//go:build !windows

package update

import (
	"io"
	"os"
)

const (
	executableExt  = ""
	executableName = "learningwiki"
	archiveExt     = ".tar.gz"
)

func extract(dst io.Writer, data []byte) error { return extractTar(dst, data) }

func replaceFile(next, current string) error { return os.Rename(next, current) }
