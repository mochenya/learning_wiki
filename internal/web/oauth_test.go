package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"learningwiki/internal/config"
	"learningwiki/internal/transport"
)

func TestOAuthAdmin(t *testing.T) {
	svc, state, _ := setupTestService(t)
	m, err := transport.NewOAuthManager(t.Context(), state, config.OAuthConfig{})
	if err != nil {
		t.Fatal(err)
	}
	const token = "lw_test_admin"
	h, err := NewHandler(Options{Caller: svc, State: state, Mode: "local", StaticToken: token, OAuthManager: m})
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Start(t.Context(), transport.Server(svc, transport.ServerOptions{}), transport.HTTPOptions{StaticToken: token, WebHandler: h, PublicURL: "https://wiki.example.com/mcp"}); err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	request := func(method, path, body, key string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		req.Host = "localhost"
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if key != "" {
			req.Header.Set("X-Admin-Token", key)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		m.ServeHTTP(w, req)
		if w.Code != want || strings.Contains(w.Body.String(), token) {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w
	}
	const path = "web/oauth"
	request("GET", path, "", "", 401)
	login := request("POST", "auth/login", `{"token":"lw_test_admin"}`, "", 200)
	cookie = login.Result().Cookies()[0]
	request("GET", path, "", "", 200)
	result := request("POST", path+"/test", `{"issuer":"https://127.0.0.1","allowed_subjects":["a"]}`, "", 200)
	if !strings.Contains(result.Body.String(), `"ok":false`) {
		t.Fatal(result.Body.String())
	}
	request("PUT", path, `{"revision":0,"config":{}}`, token, 422)
	const body = `{"revision":0,"config":{"enabled":false,"issuer":"https://auth.example.com"}}`
	request("PUT", path, body, "wrong", 403)
	request("PUT", path, body, token, 200)
	request("PUT", path, body, token, 409)
	request("DELETE", path+"?revision=1", "", token, 200)
	if m.Current().Source != "file" || m.Current().Revision != 2 {
		t.Fatal(m.Current())
	}
}
