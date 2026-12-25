package config

import (
	"path/filepath"
	"testing"
)

func TestExampleConfigLoads(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("LOCALAPPDATA", dir)

	cfg, err := Load(filepath.Join("..", "..", "docs", "config.example.toml"))
	if err != nil {
		t.Fatalf("Load example config: %v", err)
	}
	if err := cfg.CheckListener(); err != nil {
		t.Fatalf("example config CheckListener: %v", err)
	}
	if cfg.Mode != "local" || cfg.Auth.Env != "" || cfg.Auth.File != "" || cfg.Log.Level != "" || cfg.Log.Format != "" {
		t.Fatalf("unexpected example config defaults: mode=%q explicitToken=%t log=%+v", cfg.Mode, cfg.Auth.Env != "" || cfg.Auth.File != "", cfg.Log)
	}
}
