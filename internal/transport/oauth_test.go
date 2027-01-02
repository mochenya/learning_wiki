package transport

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"learningwiki/internal/app"
	"learningwiki/internal/config"
	"learningwiki/internal/sqlite"
)

type fakeIdP struct {
	server *httptest.Server
	key    *rsa.PrivateKey
	kid    string
}

func newFakeIdP(t *testing.T) *fakeIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	idp := &fakeIdP{key: key, kid: "test-key-1"}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                idp.server.URL,
			"authorization_endpoint":                idp.server.URL + "/authorize",
			"token_endpoint":                        idp.server.URL + "/token",
			"jwks_uri":                              idp.server.URL + "/jwks.json",
			"response_types_supported":              []string{"code"},
			"code_challenge_methods_supported":      []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"none"},
		})
	})
	mux.HandleFunc("/jwks.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		pub := &idp.key.PublicKey
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{{
				"kty": "RSA",
				"use": "sig",
				"alg": "RS256",
				"kid": idp.kid,
				"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
			}},
		})
	})
	idp.server = httptest.NewServer(mux)
	t.Cleanup(idp.server.Close)
	return idp
}

func (f *fakeIdP) sign(t *testing.T, key *rsa.PrivateKey, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = f.kid
	raw, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func newTestMCPServer(t *testing.T) *mcp.Server {
	t.Helper()
	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "wiki.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	svc, err := app.New(db)
	if err != nil {
		t.Fatal(err)
	}
	return Server(svc, ServerOptions{})
}

func TestOAuthResourceServerAndDualTrack(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	idp := newFakeIdP(t)
	publicURL := "https://wiki.example.com/mcp"
	wantMetaURL := "https://wiki.example.com/.well-known/oauth-protected-resource/mcp"
	staticToken := "lw_static_cli_token"

	h, err := NewHTTPHandler(ctx, newTestMCPServer(t), HTTPOptions{
		StaticToken: staticToken,
		PublicURL:   publicURL,
		OAuth: config.OAuthConfig{
			Enabled:         true,
			Issuer:          idp.server.URL,
			AllowedSubjects: []string{"user-mochen"},
			RequiredScopes:  []string{"wiki"},
		},
		HTTPClient: idp.server.Client(),
	})
	if err != nil {
		t.Fatalf("NewHTTPHandler: %v", err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	// 1. RFC 9728 元数据端点（根路径和 /mcp 后缀）均公开可访问并支持 CORS。
	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		resp, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		var meta map[string]any
		err = json.NewDecoder(resp.Body).Decode(&meta)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: status=%d err=%v", path, resp.StatusCode, err)
		}
		if resp.Header.Get("Access-Control-Allow-Origin") != "*" {
			t.Fatalf("%s: missing CORS header", path)
		}
		if meta["resource"] != publicURL {
			t.Fatalf("%s: resource=%v want %s", path, meta["resource"], publicURL)
		}
		servers, _ := meta["authorization_servers"].([]any)
		if len(servers) != 1 || servers[0] != idp.server.URL {
			t.Fatalf("%s: authorization_servers=%v", path, servers)
		}

		// OPTIONS 预检不应返回 401/403/405。
		optReq, _ := http.NewRequestWithContext(ctx, http.MethodOptions, srv.URL+path, nil)
		optReq.Header.Set("Origin", "https://chatgpt.com")
		optResp, err := srv.Client().Do(optReq)
		if err != nil {
			t.Fatal(err)
		}
		optResp.Body.Close()
		if optResp.StatusCode >= 400 {
			t.Fatalf("OPTIONS %s: status=%d", path, optResp.StatusCode)
		}
	}

	// 2. 无 Token 请求返回 401，且 WWW-Authenticate 指向 resource_metadata。
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/mcp", strings.NewReader("{}"))
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status=%d want 401", resp.StatusCode)
	}
	wwwAuth := resp.Header.Get("WWW-Authenticate")
	if !strings.Contains(wwwAuth, `resource_metadata="`+wantMetaURL+`"`) {
		t.Fatalf("WWW-Authenticate=%q missing resource_metadata", wwwAuth)
	}

	// 3. 合法 OAuth JWT（scope 字符串与 scp 数组）与静态 Token 均可通过真实 MCP 客户端调用工具。
	validJWT := idp.sign(t, idp.key, jwt.MapClaims{
		"iss":   idp.server.URL,
		"sub":   "user-mochen",
		"aud":   publicURL,
		"exp":   time.Now().Add(5 * time.Minute).Unix(),
		"scope": "openid wiki",
	})
	validSCPJWT := idp.sign(t, idp.key, jwt.MapClaims{
		"iss": idp.server.URL,
		"sub": "user-mochen",
		"aud": []string{publicURL},
		"exp": time.Now().Add(5 * time.Minute).Unix(),
		"scp": []string{"wiki"},
	})
	for _, tc := range []struct {
		name  string
		token string
	}{
		{"oauth-jwt-scope", validJWT},
		{"oauth-jwt-scp", validSCPJWT},
		{"static-token", staticToken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil)
			httpClient := &http.Client{Timeout: 10 * time.Second, Transport: bearer(tc.token)}
			session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: httpClient}, nil)
			if err != nil {
				t.Fatalf("connect: %v", err)
			}
			defer session.Close()
			tools, err := session.ListTools(ctx, nil)
			if err != nil || len(tools.Tools) != 8 {
				t.Fatalf("ListTools: %v %v", tools, err)
			}
		})
	}

	// 4. 各类非法 Token 与权限不足必须被拒绝。
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	hs256Tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss":   idp.server.URL,
		"sub":   "user-mochen",
		"aud":   publicURL,
		"exp":   time.Now().Add(5 * time.Minute).Unix(),
		"scope": "wiki",
	}).SignedString([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	noneHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	nonePayload := base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"` + idp.server.URL + `","sub":"user-mochen","aud":"` + publicURL + `","exp":4102444800,"scope":"wiki"}`))
	noneTok := noneHeader + "." + nonePayload + "."

	rejectCases := []struct {
		name   string
		token  string
		origin string
		status int
	}{
		{
			name: "wrong audience",
			token: idp.sign(t, idp.key, jwt.MapClaims{
				"iss": idp.server.URL, "sub": "user-mochen", "aud": "https://other.example.com/mcp",
				"exp": time.Now().Add(5 * time.Minute).Unix(), "scope": "wiki",
			}),
			status: http.StatusUnauthorized,
		},
		{
			name: "stranger subject",
			token: idp.sign(t, idp.key, jwt.MapClaims{
				"iss": idp.server.URL, "sub": "user-stranger", "aud": publicURL,
				"exp": time.Now().Add(5 * time.Minute).Unix(), "scope": "wiki",
			}),
			status: http.StatusUnauthorized,
		},
		{
			name: "wrong issuer",
			token: idp.sign(t, idp.key, jwt.MapClaims{
				"iss": "https://evil-idp.example.com", "sub": "user-mochen", "aud": publicURL,
				"exp": time.Now().Add(5 * time.Minute).Unix(), "scope": "wiki",
			}),
			status: http.StatusUnauthorized,
		},
		{
			name: "expired jwt",
			token: idp.sign(t, idp.key, jwt.MapClaims{
				"iss": idp.server.URL, "sub": "user-mochen", "aud": publicURL,
				"exp": time.Now().Add(-5 * time.Minute).Unix(), "scope": "wiki",
			}),
			status: http.StatusUnauthorized,
		},
		{
			name: "missing exp",
			token: idp.sign(t, idp.key, jwt.MapClaims{
				"iss": idp.server.URL, "sub": "user-mochen", "aud": publicURL, "scope": "wiki",
			}),
			status: http.StatusUnauthorized,
		},
		{
			name: "missing required scope",
			token: idp.sign(t, idp.key, jwt.MapClaims{
				"iss": idp.server.URL, "sub": "user-mochen", "aud": publicURL,
				"exp": time.Now().Add(5 * time.Minute).Unix(), "scope": "other",
			}),
			status: http.StatusForbidden,
		},
		{
			name: "wrong signing key",
			token: idp.sign(t, otherKey, jwt.MapClaims{
				"iss": idp.server.URL, "sub": "user-mochen", "aud": publicURL,
				"exp": time.Now().Add(5 * time.Minute).Unix(), "scope": "wiki",
			}),
			status: http.StatusUnauthorized,
		},
		{
			name:   "hs256 algorithm confusion",
			token:  hs256Tok,
			status: http.StatusUnauthorized,
		},
		{
			name:   "alg none",
			token:  noneTok,
			status: http.StatusUnauthorized,
		},
		{
			name:   "wrong static token",
			token:  "lw_wrong_token",
			status: http.StatusUnauthorized,
		},
		{
			name:   "untrusted origin",
			token:  validJWT,
			origin: "https://evil.example.com",
			status: http.StatusForbidden,
		},
	}
	for _, tc := range rejectCases {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/mcp", strings.NewReader("{}"))
			req.Header.Set("Authorization", "Bearer "+tc.token)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			resp, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != tc.status {
				t.Fatalf("%s: status=%d want %d", tc.name, resp.StatusCode, tc.status)
			}
		})
	}

	// 5. 与 public_url 同源的 Origin（反代终止 TLS 场景）应通过 Origin 检查。
	originReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	originReq.Header.Set("Authorization", "Bearer "+validJWT)
	originReq.Header.Set("Origin", "https://wiki.example.com")
	originReq.Header.Set("Content-Type", "application/json")
	originReq.Header.Set("Accept", "application/json, text/event-stream")
	originResp, err := srv.Client().Do(originReq)
	if err != nil {
		t.Fatal(err)
	}
	originResp.Body.Close()
	if originResp.StatusCode != http.StatusOK {
		t.Fatalf("public_url origin status=%d want 200", originResp.StatusCode)
	}
}

func TestPureOAuthRejectsStaticToken(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	idp := newFakeIdP(t)
	h, err := NewHTTPHandler(ctx, newTestMCPServer(t), HTTPOptions{
		PublicURL: "https://wiki.example.com/mcp",
		OAuth: config.OAuthConfig{
			Enabled:         true,
			Issuer:          idp.server.URL,
			AllowedSubjects: []string{"user-mochen"},
		},
		HTTPClient: idp.server.Client(),
	})
	if err != nil {
		t.Fatalf("NewHTTPHandler: %v", err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/mcp", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer lw_should_fail")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401", resp.StatusCode)
	}
}
