package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOAuthConfigLoadAndOptionalToken(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("LEARNINGWIKI_TOKEN", "")
	t.Setenv("CUSTOM_LW_TOKEN", "")

	cfgPath := filepath.Join(dir, "oauth.toml")
	raw := `
mode = "local"

[server]
listen = "127.0.0.1:8765"
public_url = "https://wiki.example.com/mcp"

[auth.oauth]
enabled = true
issuer = "https://tenant.auth.example.com/"
allowed_subjects = ["auth0|user-1"]
required_scopes = ["wiki"]
`
	if err := os.WriteFile(cfgPath, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load valid OAuth config: %v", err)
	}
	if !c.Auth.OAuth.Enabled || c.Server.PublicURL != "https://wiki.example.com/mcp" {
		t.Fatalf("unexpected oauth config: %+v", c)
	}

	// 纯 OAuth 模式下未设置默认环境变量时允许无静态 Token。
	tok, err := c.OptionalToken()
	if err != nil || tok != "" {
		t.Fatalf("OptionalToken pure OAuth = (%q, %v), want (\"\", nil)", tok, err)
	}

	// 若设置了默认环境变量，则自动进入静态 Token + OAuth 双轨模式。
	t.Setenv("LEARNINGWIKI_TOKEN", "lw_dual_secret")
	tok, err = c.OptionalToken()
	if err != nil || tok != "lw_dual_secret" {
		t.Fatalf("OptionalToken dual-track = (%q, %v), want (\"lw_dual_secret\", nil)", tok, err)
	}

	// 显式指定 token_env 但变量为空时必须报错，不能静默忽略。
	explicitPath := filepath.Join(dir, "explicit.toml")
	explicitRaw := raw + "\n[auth]\ntoken_env = \"CUSTOM_LW_TOKEN\"\n"
	if err := os.WriteFile(explicitPath, []byte(explicitRaw), 0600); err != nil {
		t.Fatal(err)
	}
	c2, err := Load(explicitPath)
	if err != nil {
		t.Fatalf("Load explicit token_env: %v", err)
	}
	if _, err := c2.OptionalToken(); err == nil {
		t.Fatal("expected error when explicit token_env is empty")
	}
}

func TestOAuthConfigRejectsInvalid(t *testing.T) {
	cases := []struct {
		name string
		toml string
	}{
		{
			name: "missing public_url",
			toml: "[auth.oauth]\nenabled = true\nissuer = 'https://idp.example.com'\nallowed_subjects = ['u1']\n",
		},
		{
			name: "http public_url non-loopback",
			toml: "[server]\npublic_url = 'http://wiki.example.com/mcp'\n[auth.oauth]\nenabled = true\nissuer = 'https://idp.example.com'\nallowed_subjects = ['u1']\n",
		},
		{
			name: "public_url with query",
			toml: "[server]\npublic_url = 'https://wiki.example.com/mcp?a=1'\n[auth.oauth]\nenabled = true\nissuer = 'https://idp.example.com'\nallowed_subjects = ['u1']\n",
		},
		{
			name: "missing issuer",
			toml: "[server]\npublic_url = 'https://wiki.example.com/mcp'\n[auth.oauth]\nenabled = true\nallowed_subjects = ['u1']\n",
		},
		{
			name: "http issuer non-loopback",
			toml: "[server]\npublic_url = 'https://wiki.example.com/mcp'\n[auth.oauth]\nenabled = true\nissuer = 'http://idp.example.com'\nallowed_subjects = ['u1']\n",
		},
		{
			name: "invalid jwks_url",
			toml: "[server]\npublic_url = 'https://wiki.example.com/mcp'\n[auth.oauth]\nenabled = true\nissuer = 'https://idp.example.com'\njwks_url = 'http://idp.example.com/jwks.json'\nallowed_subjects = ['u1']\n",
		},
		{
			name: "missing allowed_subjects",
			toml: "[server]\npublic_url = 'https://wiki.example.com/mcp'\n[auth.oauth]\nenabled = true\nissuer = 'https://idp.example.com'\n",
		},
		{
			name: "blank allowed_subject",
			toml: "[server]\npublic_url = 'https://wiki.example.com/mcp'\n[auth.oauth]\nenabled = true\nissuer = 'https://idp.example.com'\nallowed_subjects = ['   ']\n",
		},
		{
			name: "whitespace in required_scope",
			toml: "[server]\npublic_url = 'https://wiki.example.com/mcp'\n[auth.oauth]\nenabled = true\nissuer = 'https://idp.example.com'\nallowed_subjects = ['u1']\nrequired_scopes = ['wiki read']\n",
		},
		{
			name: "remote mode with oauth",
			toml: "mode = 'remote'\n[remote]\nurl = 'https://wiki.example.com/mcp'\n[auth.oauth]\nenabled = true\nissuer = 'https://idp.example.com'\nallowed_subjects = ['u1']\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(p, []byte(tc.toml), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(p); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestOAuthConfigRoundTrip(t *testing.T) {
	t.Setenv("LEARNINGWIKI_TOKEN", "")
	t.Setenv("CUSTOM_LW_TOKEN", "")
	for _, tc := range []struct {
		name, auth string
		explicit   bool
	}{
		{"未配置凭据来源", "", false},
		{"旧配置显式空值", "token_env = '   '", true},
		{"显式指定默认变量", "token_env = 'LEARNINGWIKI_TOKEN'", true},
		{"显式指定其他变量", "token_env = 'CUSTOM_LW_TOKEN'", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			raw := "[storage]\npath='~/wiki.db'\n[server]\npublic_url='https://wiki.example.com/mcp'\n[auth]\n" + tc.auth + "\n[auth.oauth]\nenabled=true\nissuer='https://id.example.com'\nallowed_subjects=['user']\n"
			if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
			loaded, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			// 模拟本机 Web API 读取配置，只修改日志设置后原样提交。
			body, err := json.Marshal(loaded)
			if err != nil {
				t.Fatal(err)
			}
			var edited Config
			if err := json.Unmarshal(body, &edited); err != nil {
				t.Fatal(err)
			}
			edited.Log.Level = "warn"
			if err := Save(path, edited); err != nil {
				t.Fatal(err)
			}
			reloaded, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := reloaded.OptionalToken(); (err != nil) != tc.explicit {
				t.Fatalf("保存后静态凭据要求发生变化，explicit=%t, err=%v", tc.explicit, err)
			}
		})
	}
}
