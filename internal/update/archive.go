package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
)

const maxBinary = 128 << 20

var errArchive = errors.New("发布包应仅包含与平台匹配的可执行文件")

func extractTar(dst io.Writer, data []byte) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	h, err := tr.Next()
	if err != nil || h.Typeflag != tar.TypeReg || h.Name != "learningwiki" || h.Size <= 0 || h.Size > maxBinary {
		return errArchive
	}
	if _, err = io.Copy(dst, tr); err != nil {
		return err
	}
	if _, err = tr.Next(); !errors.Is(err, io.EOF) {
		return errArchive
	}
	return nil
}

func extractZip(dst io.Writer, data []byte) error {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) != 1 {
		return errArchive
	}
	f := z.File[0]
	if f.Name != "learningwiki.exe" || !f.Mode().IsRegular() || f.UncompressedSize64 == 0 || f.UncompressedSize64 > maxBinary {
		return errArchive
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	// 写入调用方创建的临时文件，绝不使用包内路径创建文件。
	n, err := io.Copy(dst, io.LimitReader(r, maxBinary+1))
	if err != nil {
		return err
	}
	if n != int64(f.UncompressedSize64) {
		return errArchive
	}
	return nil
}
