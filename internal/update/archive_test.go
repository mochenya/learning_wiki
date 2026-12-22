package update

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

func TestRejectUnexpectedZIP(t *testing.T) {
	for _, names := range [][]string{{"../learningwiki.exe"}, {"learningwiki"}, {"learningwiki.exe", "extra"}} {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		for _, name := range names {
			f, err := z.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = io.WriteString(f, "payload"); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		if err := extractZip(io.Discard, buf.Bytes()); err == nil {
			t.Fatal(names)
		}
	}
}
