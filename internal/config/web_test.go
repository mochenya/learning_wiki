package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWebConfigSaveAndReload(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("LOCALAPPDATA", dir)

	cfgPath := filepath.Join(dir, "config.toml")
	var c Config
	c.Mode = "local"
	c.Storage.Path = filepath.Join(dir, "data", "learningwiki.db")
	c.Server.Listen = "127.0.0.1:8765"
	c.Server.PublicURL = "https://wiki.example.com/mcp"
	c.Server.TrustedProxies = []string{"127.0.0.1", "::1/128", "10.0.0.0/8"}
	c.Auth.Env = "LEARNINGWIKI_TOKEN"
	c.Web.Enabled = true
	c.Log.Level = "DEBUG"
	c.Log.Format = "TEXT"

	if err := Save(cfgPath, c); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("saved config file is empty")
	}

	got, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !got.Web.Enabled {
		t.Fatal("expected web.enabled = true")
	}
	if got.Log.Level != "debug" || got.Log.Format != "text" {
		t.Fatalf("got.Log = %+v, want {Level:debug Format:text}", got.Log)
	}
	prefixes, err := got.ParseTrustedProxies()
	if err != nil || len(prefixes) != 3 {
		t.Fatalf("ParseTrustedProxies = (%v, %v)", prefixes, err)
	}
	statePath, err := got.WebStatePath()
	if err != nil {
		t.Fatalf("WebStatePath: %v", err)
	}
	wantState := filepath.Join(dir, "data", "web.db")
	if statePath != wantState {
		t.Fatalf("WebStatePath = %q, want %q", statePath, wantState)
	}
}

func TestWebConfigRejectsInvalid(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "learningwiki.db")

	cases := []struct {
		name string
		edit func(*Config)
	}{
		{
			name: "default state path equals storage path",
			edit: func(c *Config) {
				c.Web.Enabled = true
				c.Storage.Path = filepath.Join(dir, "web.db")
			},
		},
		{
			name: "invalid trusted proxy",
			edit: func(c *Config) { c.Server.TrustedProxies = []string{"not-an-ip"} },
		},
		{
			name: "blank trusted proxy",
			edit: func(c *Config) { c.Server.TrustedProxies = []string{"   "} },
		},
		{
			name: "state path equals storage path",
			edit: func(c *Config) { c.Web.StatePath = dbPath },
		},
		{
			name: "non-loopback listen without tls",
			edit: func(c *Config) { c.Server.Listen = "0.0.0.0:8765" },
		},
		{
			name: "invalid log level",
			edit: func(c *Config) { c.Log.Level = "trace" },
		},
		{
			name: "invalid log format",
			edit: func(c *Config) { c.Log.Format = "yaml" },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var c Config
			c.Mode = "local"
			c.Storage.Path = dbPath
			c.Server.Listen = "127.0.0.1:8765"
			c.Auth.Env = "LEARNINGWIKI_TOKEN"
			tc.edit(&c)
			if err := Save(filepath.Join(dir, tc.name+".toml"), c); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
