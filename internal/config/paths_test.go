package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPlatformPaths(t *testing.T) {
	home := t.TempDir()
	local := filepath.Join(home, "Local")
	roaming := filepath.Join(home, "Roaming")
	support := filepath.Join(home, "Library", "Application Support")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", roaming)
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("LEARNINGWIKI_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")

	dir := filepath.Join(home, ".config")
	switch runtime.GOOS {
	case "windows":
		dir = roaming
	case "darwin":
		dir = support
	}
	if got, err := Path(""); err != nil || got != filepath.Join(dir, "learningwiki", "config.toml") {
		t.Fatalf("config path = %q, %v", got, err)
	}

	check := func(platform, base string) {
		t.Helper()
		want := filepath.Join(base, "learningwiki", "learningwiki.db")
		if got, err := databasePath(platform); err != nil || got != want {
			t.Fatalf("%s: got %q, %v, want %q", platform, got, err, want)
		}
	}
	check("linux", filepath.Join(home, ".local", "share"))
	xdg := filepath.Join(home, "xdg")
	t.Setenv("XDG_DATA_HOME", xdg)
	check("linux", xdg)
	check("darwin", support)
	check("windows", local)

	old := filepath.Join(xdg, "learningwiki", "learningwiki.db")
	if err := os.MkdirAll(filepath.Dir(old), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, nil, 0600); err != nil {
		t.Fatal(err)
	}
	check("windows", local)
	if err := os.WriteFile(old, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	check("darwin", xdg)
	check("windows", xdg)
}

func TestExplicitPaths(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("LOCALAPPDATA", "")
	t.Setenv("LEARNINGWIKI_CONFIG", "~/custom.toml")
	if err := os.WriteFile(filepath.Join(dir, "custom.toml"), []byte("[storage]\npath = '~/个人 Wiki/a.db'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Load("")
	if err != nil || c.Storage.Path != filepath.Join(dir, "个人 Wiki", "a.db") {
		t.Fatalf("storage.path = %q, %v", c.Storage.Path, err)
	}
	if got, err := Path("~/override.toml"); err != nil || got != filepath.Join(dir, "override.toml") {
		t.Fatalf("config override = %q, %v", got, err)
	}
}
