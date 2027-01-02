package config

import (
	"os"
	"path/filepath"
	"slices"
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
			name: "tls cert without key",
			edit: func(c *Config) { c.Server.Cert = "/tmp/cert.pem" },
		},
		{
			name: "invalid listen address",
			edit: func(c *Config) { c.Server.Listen = "invalid-listen" },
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

func TestCheckListenerAllowsNonLoopbackHTTP(t *testing.T) {
	dir := t.TempDir()
	var c Config
	c.Mode = "local"
	c.Storage.Path = filepath.Join(dir, "learningwiki.db")
	c.Server.Listen = "0.0.0.0:8765"
	c.Auth.Env = "LEARNINGWIKI_TOKEN"

	if err := c.CheckListener(); err != nil {
		t.Fatalf("CheckListener(0.0.0.0:8765) = %v, want nil", err)
	}
	if err := Save(filepath.Join(dir, "config.toml"), c); err != nil {
		t.Fatalf("Save(0.0.0.0:8765) = %v, want nil", err)
	}
}

func TestLoadEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("LEARNINGWIKI_CONFIG", "")

	t.Run("defaults without file", func(t *testing.T) {
		t.Setenv(EnvListen, "0.0.0.0:8765")
		t.Setenv(EnvPublicURL, "https://wiki.example.com/mcp")
		t.Setenv(EnvTrustedProxies, "127.0.0.1/32, ::1/128, 172.16.0.0/12")
		t.Setenv(EnvWebEnabled, "true")

		cfg, err := Load("")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Server.Listen != "0.0.0.0:8765" {
			t.Fatalf("Listen = %q, want 0.0.0.0:8765", cfg.Server.Listen)
		}
		if cfg.Server.PublicURL != "https://wiki.example.com/mcp" {
			t.Fatalf("PublicURL = %q, want https://wiki.example.com/mcp", cfg.Server.PublicURL)
		}
		if !cfg.Web.Enabled {
			t.Fatal("expected Web.Enabled = true")
		}
		if len(cfg.Server.TrustedProxies) != 3 || cfg.Server.TrustedProxies[2] != "172.16.0.0/12" {
			t.Fatalf("TrustedProxies = %v", cfg.Server.TrustedProxies)
		}
	})

	t.Run("override toml and ignore blank env", func(t *testing.T) {
		cfgPath := filepath.Join(dir, "override.toml")
		raw := `
mode = "local"

[server]
listen = "127.0.0.1:8765"
public_url = "https://old.example.com/mcp"
trusted_proxies = ["127.0.0.1/32"]

[web]
enabled = true
`
		if err := os.WriteFile(cfgPath, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		t.Setenv(EnvListen, "0.0.0.0:9000")
		t.Setenv(EnvPublicURL, "")
		t.Setenv(EnvTrustedProxies, "   ")
		t.Setenv(EnvWebEnabled, "false")

		cfg, err := Load(cfgPath)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Server.Listen != "0.0.0.0:9000" {
			t.Fatalf("Listen = %q, want 0.0.0.0:9000", cfg.Server.Listen)
		}
		if cfg.Server.PublicURL != "https://old.example.com/mcp" {
			t.Fatalf("blank env clobbered PublicURL: %q", cfg.Server.PublicURL)
		}
		if len(cfg.Server.TrustedProxies) != 1 || cfg.Server.TrustedProxies[0] != "127.0.0.1/32" {
			t.Fatalf("blank env clobbered TrustedProxies: %v", cfg.Server.TrustedProxies)
		}
		if cfg.Web.Enabled {
			t.Fatal("expected EnvWebEnabled=false to override toml true")
		}
	})

	t.Run("reject invalid env", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			env  string
			val  string
		}{
			{name: "invalid bool", env: EnvWebEnabled, val: "maybe"},
			{name: "only commas", env: EnvTrustedProxies, val: " , , "},
			{name: "invalid proxy", env: EnvTrustedProxies, val: "127.0.0.1/32,not-an-ip"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Setenv(EnvListen, "")
				t.Setenv(EnvPublicURL, "")
				t.Setenv(EnvTrustedProxies, "")
				t.Setenv(EnvWebEnabled, "")
				t.Setenv(tc.env, tc.val)
				if _, err := Load(""); err == nil {
					t.Fatalf("expected error for %s=%q", tc.env, tc.val)
				}
			})
		}
	})
}

func TestSaveDoesNotMutateCallerSlices(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")

	proxies := []string{" 127.0.0.1 ", " ::1/128 "}
	subjects := []string{" auth0|user-1 "}
	scopes := []string{" wiki "}

	var c Config
	c.Mode = "local"
	c.Storage.Path = filepath.Join(dir, "learningwiki.db")
	c.Server.Listen = "127.0.0.1:8765"
	c.Server.PublicURL = "https://wiki.example.com/mcp"
	c.Server.TrustedProxies = proxies
	c.Auth.OAuth.Enabled = true
	c.Auth.OAuth.Issuer = "https://idp.example.com"
	c.Auth.OAuth.AllowedSubjects = subjects
	c.Auth.OAuth.RequiredScopes = scopes

	if err := Save(cfgPath, c); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !slices.Equal(proxies, []string{" 127.0.0.1 ", " ::1/128 "}) {
		t.Fatalf("Save mutated caller TrustedProxies: %v", proxies)
	}
	if !slices.Equal(subjects, []string{" auth0|user-1 "}) {
		t.Fatalf("Save mutated caller AllowedSubjects: %v", subjects)
	}
	if !slices.Equal(scopes, []string{" wiki "}) {
		t.Fatalf("Save mutated caller RequiredScopes: %v", scopes)
	}

	got, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !slices.Equal(got.Server.TrustedProxies, []string{"127.0.0.1", "::1/128"}) {
		t.Fatalf("loaded TrustedProxies = %v", got.Server.TrustedProxies)
	}
	if !slices.Equal(got.Auth.OAuth.AllowedSubjects, []string{"auth0|user-1"}) {
		t.Fatalf("loaded AllowedSubjects = %v", got.Auth.OAuth.AllowedSubjects)
	}
	if !slices.Equal(got.Auth.OAuth.RequiredScopes, []string{"wiki"}) {
		t.Fatalf("loaded RequiredScopes = %v", got.Auth.OAuth.RequiredScopes)
	}
}

func TestCheckEndpointURLAndLoopback(t *testing.T) {
	valid := []struct {
		raw        string
		allowQuery bool
	}{
		{"https://wiki.example.com/mcp", false},
		{"http://localhost:8765/mcp", false},
		{"http://127.0.0.1:8765/mcp", false},
		{"http://[::1]:8765/mcp", false},
		{"http://[::ffff:127.0.0.1]:8765/mcp", false},
		{"https://idp.example.com/jwks.json?v=1", true},
	}
	for _, tc := range valid {
		if err := CheckEndpointURL(tc.raw, tc.allowQuery); err != nil {
			t.Fatalf("CheckEndpointURL(%q, %v) = %v, want nil", tc.raw, tc.allowQuery, err)
		}
	}

	invalid := []struct {
		raw        string
		allowQuery bool
	}{
		{"", false},
		{"http://wiki.example.com/mcp", false},
		{"https://user:pass@wiki.example.com/mcp", false},
		{"https://wiki.example.com/mcp#frag", false},
		{"https://wiki.example.com/mcp?a=1", false},
		{"ftp://wiki.example.com/mcp", false},
	}
	for _, tc := range invalid {
		if err := CheckEndpointURL(tc.raw, tc.allowQuery); err == nil {
			t.Fatalf("CheckEndpointURL(%q, %v) = nil, want error", tc.raw, tc.allowQuery)
		}
	}

	if !IsLoopbackListen("127.0.0.1:8765") || !IsLoopbackListen("[::1]:8765") || !IsLoopbackListen("localhost:8765") {
		t.Fatal("expected loopback addresses to return true")
	}
	if IsLoopbackListen("0.0.0.0:8765") || IsLoopbackListen("example.com:8765") || IsLoopbackListen("invalid") {
		t.Fatal("expected non-loopback or invalid listen addresses to return false")
	}
}
