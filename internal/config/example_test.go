package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestExampleConfigLoadAndCoverage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("LOCALAPPDATA", dir)

	examplePath := filepath.Join("..", "..", "docs", "config.example.toml")
	cfg, err := Load(examplePath)
	if err != nil {
		t.Fatalf("Load example config: %v", err)
	}
	if err := cfg.CheckListener(); err != nil {
		t.Fatalf("example config CheckListener: %v", err)
	}

	if cfg.Mode != "local" {
		t.Fatalf("cfg.Mode = %q, want %q", cfg.Mode, "local")
	}
	if cfg.Server.Listen != "127.0.0.1:8765" {
		t.Fatalf("cfg.Server.Listen = %q, want %q", cfg.Server.Listen, "127.0.0.1:8765")
	}
	// 保持 token_env 注释，避免启用 OAuth 纯模式时因未设环境变量而启动失败。
	if cfg.staticTokenExplicit {
		t.Fatal("example config must not mark static token source as explicit")
	}
	if cfg.Auth.Env != "LEARNINGWIKI_TOKEN" {
		t.Fatalf("cfg.Auth.Env = %q, want %q", cfg.Auth.Env, "LEARNINGWIKI_TOKEN")
	}
	if cfg.Auth.OAuth.Enabled {
		t.Fatal("example config should keep auth.oauth.enabled = false by default")
	}
	if cfg.Web.Enabled {
		t.Fatal("example config should keep web.enabled = false by default")
	}
	// 保持 log 项注释，避免覆盖 mcp stdio 默认仅输出 error 的行为。
	if cfg.Log.Level != "" || cfg.Log.Format != "" {
		t.Fatalf("example config should leave log options commented, got %+v", cfg.Log)
	}

	raw, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatalf("ReadFile example config: %v", err)
	}
	content := string(raw)
	for _, key := range collectTOMLKeys(reflect.TypeOf(Config{})) {
		if !strings.Contains(content, key) {
			t.Errorf("docs/config.example.toml 缺少配置项 %q 的说明或示例", key)
		}
	}
}

func collectTOMLKeys(t reflect.Type) []string {
	var keys []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		tag := f.Tag.Get("toml")
		if tag == "" || tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if name == "" {
			continue
		}
		keys = append(keys, name)
		if f.Type.Kind() == reflect.Struct {
			keys = append(keys, collectTOMLKeys(f.Type)...)
		}
	}
	return keys
}
