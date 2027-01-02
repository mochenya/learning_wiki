//go:build linux || darwin

package update

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0755); err != nil {
		t.Fatal(err)
	}
}

func program(version string) []byte {
	return []byte(fmt.Sprintf("#!/bin/sh\necho '\"%s\"'\n", version))
}

func pack(t *testing.T, name, version string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	w := tar.NewWriter(gz)
	data := program(version)
	if err := w.WriteHeader(&tar.Header{Name: name, Size: int64(len(data)), Mode: 0755}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func filename(v string) string {
	return fmt.Sprintf("learningwiki_%s_%s_%s.tar.gz", v, runtime.GOOS, runtime.GOARCH)
}

func TestUpdate(t *testing.T) {
	for _, tc := range []struct {
		name, target, version, entry      string
		check, badSum, unmanaged, wantErr bool
	}{
		{name: "upgrade", target: "v0.10.0"},
		{name: "check", check: true, unmanaged: true},
		{name: "checksum", badSum: true, wantErr: true},
		{name: "wrong binary", version: "0.11.0", wantErr: true},
		{name: "unsafe path", entry: "../learningwiki", wantErr: true},
		{name: "unmanaged", unmanaged: true, wantErr: true},
		{name: "downgrade", target: "0.8.0", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "learningwiki")
			write(t, path, program("0.9.0"))
			if !tc.unmanaged {
				write(t, filepath.Join(dir, ".learningwiki-install"), []byte(path+"\n"))
			}
			data := pack(t, cmp.Or(tc.entry, "learningwiki"), cmp.Or(tc.version, "0.10.0"))
			sum := sha256.Sum256(data)
			if tc.badSum {
				sum[0]++
			}
			name := filename("0.10.0")
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/latest/download/checksums.txt", "/download/v0.10.0/checksums.txt":
					if _, err := fmt.Fprintf(w, "%x  %s\n", sum, name); err != nil {
						t.Error(err)
					}
				case "/download/v0.10.0/" + name:
					if tc.check || tc.unmanaged {
						t.Error("不应下载二进制")
					}
					if _, err := w.Write(data); err != nil {
						t.Error(err)
					}
				default:
					t.Errorf("意外请求 %s", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer s.Close()
			u := updater{client: s.Client(), base: s.URL, current: "0.9.0", path: path}
			got, err := u.run(t.Context(), tc.target, tc.check)
			if (err != nil) != tc.wantErr {
				t.Fatalf("%+v %v", got, err)
			}
			want := "0.9.0"
			if !tc.wantErr && !tc.check {
				want = "0.10.0"
			}
			if got.Updated != (want != "0.9.0") || (!tc.wantErr && !got.Available) {
				t.Fatal(got)
			}
			if err := verify(t.Context(), path, want); err != nil {
				t.Fatal(err)
			}
			if items, _ := filepath.Glob(filepath.Join(dir, ".learningwiki-new-*")); len(items) > 0 {
				t.Fatal(items)
			}
		})
	}
}

func TestInstaller(t *testing.T) {
	// 仅替换测试进程的 curl，生产脚本始终使用官方 HTTPS 地址。
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin with spaces")
	data := pack(t, "learningwiki", "0.10.0")
	name := filename("0.10.0")
	write(t, filepath.Join(dir, name), data)
	write(t, filepath.Join(dir, "curl"), []byte(`#!/bin/sh
while [ "$1" != "-o" ]; do shift; done
cp "$FIXTURES/${3##*/}" "$2"
`))
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("FIXTURES", dir)
	t.Setenv("LEARNINGWIKI_INSTALL_DIR", bin)
	t.Setenv("LEARNINGWIKI_VERSION", "")
	run := func(wantErr bool) {
		t.Helper()
		out, err := exec.Command("sh", "../../scripts/install.sh").CombinedOutput()
		if (err != nil) != wantErr {
			t.Fatalf("%s %v", out, err)
		}
	}
	sums := filepath.Join(dir, "checksums.txt")
	write(t, sums, []byte(fmt.Sprintf("%s  %s\n", strings.Repeat("0", 64), name)))
	run(true)
	write(t, sums, []byte(fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name)))
	run(false)
	run(true)
	path, err := filepath.EvalSymlinks(filepath.Join(bin, "learningwiki"))
	if err != nil {
		t.Fatal(err)
	}
	if err := verify(t.Context(), path, "0.10.0"); err != nil {
		t.Fatal(err)
	}
	lock, err := lockInstall(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	if f, err := lockInstall(path); err == nil {
		_ = f.Close()
		t.Fatal("重复获得更新锁")
	}
}

func TestVersions(t *testing.T) {
	for _, v := range []string{"dev", "0.1.0-dirty", "0.1.0-1-gabcdef", "01.2.3", "1.2.3-rc.01", "1.2", "1.2.3/abc"} {
		if valid(v) {
			t.Fatal(v)
		}
	}
	line := strings.Repeat("0", 64) + "  " + filename("1.2.3-rc.1")
	if _, err := parseManifest(line, ""); err == nil {
		t.Fatal("默认不应选择候选版")
	}
	if _, err := parseManifest(line, "1.2.3-rc.1"); err != nil {
		t.Fatal(err)
	}
}

func TestManagerInstallAndRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, executableName)
	write(t, path, program("1.0.0"))
	write(t, filepath.Join(dir, ".learningwiki-install"), []byte(path+"\n"))
	data := pack(t, executableName, "1.1.0")
	version := "1.1.0"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "checksums.txt") {
			_, _ = fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(data), filename(version))
		} else {
			_, _ = w.Write(data)
		}
	}))
	defer server.Close()
	u := updater{client: server.Client(), base: server.URL, current: "1.0.0", path: path}
	for _, allow := range []bool{false, true} {
		m := newManager(t.Context(), u, allow)
		defer m.Close()
		check := func() UpdateStatus {
			t.Helper()
			if _, err := m.Check(false); err != nil {
				t.Fatal(err)
			}
			m.wg.Wait()
			return m.Status()
		}
		install := func(target string) UpdateStatus {
			t.Helper()
			if _, err := m.Install(target); err != nil {
				t.Fatal(err)
			}
			m.wg.Wait()
			return m.Status()
		}
		if s := check(); s.CanUpdate != allow || s.Phase != "available" {
			t.Fatal(s)
		}
		if _, err := m.Install(""); err == nil {
			t.Fatal("允许了空目标版本")
		}
		if _, err := m.Install("1.2.0"); err == nil {
			t.Fatal("允许了未确认的版本")
		}
		if !allow {
			if _, err := m.Install("1.1.0"); err == nil {
				t.Fatal("服务未授权自更新")
			}
			continue
		}
		version = "1.2.0"
		if s := install("1.1.0"); s.Phase != "failed" {
			t.Fatal("最新版本变化后必须重新确认", s)
		}
		version = "1.1.0"
		check()
		s := install(version)
		if s.Installed != version || s.Running != "1.0.0" || !s.RestartRequired || s.CanUpdate {
			t.Fatal(s)
		}
		if _, err := m.Check(false); err == nil {
			t.Fatal("等待重启时不能覆盖状态")
		}
		if err := m.Restart(t.Context(), func(got string) bool { return got == path }); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExternalInstall(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, executableName)
	write(t, path, program("1.0.0"))
	write(t, filepath.Join(dir, ".learningwiki-install"), []byte(path+"\n"))
	m := newManager(t.Context(), updater{path: path, current: "1.0.0"}, true)
	defer m.Close()
	write(t, path+".new", program("1.2.0"))
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
	if s := m.Status(); s.Installed != "1.2.0" || !s.RestartRequired {
		t.Fatal(s)
	}
}
