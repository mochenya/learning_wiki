package update

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// 复制测试程序模拟运行中的旧版 CLI。新版用附加的字节标识，验证替换后的文件内容。
func TestMain(m *testing.M) {
	if os.Getenv("LW_UPDATE_TEST") == "1" {
		path, err := os.Executable()
		if err != nil {
			panic(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		if os.Args[1] == "version" {
			if bytes.HasSuffix(data, []byte("fixture-v2")) {
				fmt.Println(`"2.0.0"`)
			} else {
				fmt.Println(`"1.0.0"`)
			}
			return
		}
		f, err := lockInstall(path)
		if err != nil {
			panic(err)
		}
		defer f.Close()
		if other, err := lockInstall(path); err == nil {
			other.Close()
			panic("重复获得锁")
		}
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		entry, err := w.Create("learningwiki.exe")
		if err != nil {
			panic(err)
		}
		if _, err := entry.Write(append(data, []byte("fixture-v2")...)); err != nil {
			panic(err)
		}
		if err := w.Close(); err != nil {
			panic(err)
		}
		u := updater{path: path, current: "1.0.0"}
		if err := u.replace(context.Background(), b.Bytes(), "2.0.0"); err != nil {
			panic(err)
		}
		return
	}
	os.Exit(m.Run())
}

func TestWindowsRunningExecutable(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "learningwiki.exe")
	if err = os.WriteFile(path, data, 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, ".learningwiki-install"), []byte(path+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LW_UPDATE_TEST", "1")
	if out, err := exec.Command(path, "upgrade").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err = verify(t.Context(), path, "2.0.0"); err != nil {
		t.Fatal(err)
	}
}

func TestWindowsRestore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "learningwiki.exe")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := replaceFile(filepath.Join(dir, "missing.exe"), path); err == nil {
		t.Fatal("缺少新程序时应失败")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "original" {
		t.Fatalf("%s: %v", data, err)
	}
}
