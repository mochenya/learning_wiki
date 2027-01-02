package web

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"learningwiki/internal/app"
	"learningwiki/internal/config"
	"learningwiki/internal/domain"
	"learningwiki/internal/logging"
	"learningwiki/internal/sqlite"
	"learningwiki/internal/webstate"
)

type stubLocalAdmin struct {
	cfgPath string
	cfg     config.Config
	backed  string
}

func (s *stubLocalAdmin) ConfigPath() string                 { return s.cfgPath }
func (s *stubLocalAdmin) LoadConfig() (config.Config, error) { return s.cfg, nil }
func (s *stubLocalAdmin) SaveConfig(c config.Config) error {
	if err := config.Save(s.cfgPath, c); err != nil {
		return err
	}
	loaded, err := config.Load(s.cfgPath)
	if err != nil {
		return err
	}
	s.cfg = loaded
	return nil
}
func (s *stubLocalAdmin) Doctor(context.Context) (DoctorResult, error) {
	return DoctorResult{OK: true, Mode: s.cfg.Mode, Message: "local OK"}, nil
}
func (s *stubLocalAdmin) Backup(_ context.Context, dst string) error {
	s.backed = dst
	return nil
}

func setupTestService(t *testing.T) (*app.Service, *webstate.Store, string) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "learningwiki.db")
	db, err := sqlite.Open(t.Context(), dbPath, true)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	svc, err := app.New(db)
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	raw, err := os.ReadFile("../../docs/examples/pod.create.json")
	if err != nil {
		t.Fatalf("read example: %v", err)
	}
	if _, err := svc.Call(t.Context(), "upsert_session", raw, false); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	ws, err := webstate.Open(t.Context(), filepath.Join(dir, "web.db"))
	if err != nil {
		t.Fatalf("webstate.Open: %v", err)
	}
	t.Cleanup(func() { ws.Close() })
	return svc, ws, dir
}

func TestPublicModeAuthAnonymousAndSecurity(t *testing.T) {
	svc, ws, _ := setupTestService(t)
	now := time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)

	h, err := NewHandler(Options{
		Caller:         svc,
		State:          ws,
		Mode:           "local",
		StaticToken:    "lw_master_secret_1",
		PublicURL:      "https://wiki.example.com/mcp",
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")},
		LocalMode:      false,
		Now:            func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}

	doReq := func(method, target string, body any, cookies []*http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, target, &buf)
		req.Host = "wiki.example.com"
		req.RemoteAddr = "127.0.0.1:41234"
		req.Header.Set("X-Real-IP", "203.0.113.55")
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X) Chrome/130.0")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	for _, path := range []string{"info", "update"} {
		if rr := doReq("GET", "/api/v1/system/"+path, nil, nil, nil); rr.Code != 401 {
			t.Fatalf("%s: %d", path, rr.Code)
		}
	}
	// 1. 默认关闭匿名访问：业务读接口返回 401，公网不注册 /auth/local 和 /api/v1/local/*。
	if rr := doReq("GET", "/api/v1/sessions", nil, nil, nil); rr.Code != http.StatusUnauthorized {
		t.Fatalf("private sessions status = %d, want 401", rr.Code)
	}
	if rr := doReq("GET", "/auth/local?code=anything", nil, nil, nil); rr.Code == http.StatusFound {
		t.Fatalf("public mode must not mount /auth/local, got %d", rr.Code)
	}
	if rr := doReq("GET", "/api/v1/local/config", nil, nil, nil); rr.Code != http.StatusNotFound {
		t.Fatalf("public mode must not mount /api/v1/local/config, got %d", rr.Code)
	}

	// 2. 跨源 Origin 直接拒绝 403。
	if rr := doReq("POST", "/api/v1/auth/login", map[string]string{"token": "lw_master_secret_1"}, nil, map[string]string{
		"Origin": "https://evil.invalid",
	}); rr.Code != http.StatusForbidden {
		t.Fatalf("cross-origin login status = %d, want 403", rr.Code)
	}

	// 3. 错误密钥返回 401 并记入审计日志。
	if rr := doReq("POST", "/api/v1/auth/login", map[string]string{"token": "wrong"}, nil, map[string]string{
		"Origin": "https://wiki.example.com",
	}); rr.Code != http.StatusUnauthorized {
		t.Fatalf("bad token login status = %d, want 401", rr.Code)
	}

	// 4. 正确密钥登录（带可选 device_name）：签发 HttpOnly + Secure Cookie，同时保留原始 User-Agent。
	loginRes := doReq("POST", "/api/v1/auth/login", map[string]string{"token": "lw_master_secret_1", "device_name": "主力 MacBook"}, nil, map[string]string{
		"Origin": "https://wiki.example.com",
	})
	if loginRes.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", loginRes.Code, loginRes.Body.String())
	}
	var loginInfo struct {
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(loginRes.Body.Bytes(), &loginInfo)
	cookies := loginRes.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie: %+v", cookies)
	}

	if rr := doReq("POST", "/api/v1/system/restart", nil, cookies, nil); rr.Code != 403 {
		t.Fatalf("常驻实例不得自行重启: %d", rr.Code)
	}
	// 支持随时修改当前设备的备注名，且不覆盖原始 User-Agent。
	renameRes := doReq("PATCH", "/api/v1/auth/sessions/"+loginInfo.SessionID, map[string]string{"device_name": "宿舍工作站"}, cookies, map[string]string{
		"Origin": "https://wiki.example.com",
	})
	if renameRes.Code != http.StatusOK || !strings.Contains(renameRes.Body.String(), "宿舍工作站") || !strings.Contains(renameRes.Body.String(), "Chrome/130.0") {
		t.Fatalf("rename session = %d %s", renameRes.Code, renameRes.Body.String())
	}

	// 5. 登录后读取会话列表、概念树并开启匿名只读。
	listRes := doReq("GET", "/api/v1/sessions", nil, cookies, nil)
	if listRes.Code != http.StatusOK {
		t.Fatalf("list sessions = %d %s", listRes.Code, listRes.Body.String())
	}
	var listPage struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(listRes.Body.Bytes(), &listPage)
	if len(listPage.Items) != 1 {
		t.Fatalf("expected 1 seeded session, got %+v", listPage.Items)
	}
	sessionID := listPage.Items[0].ID

	// tree 是合法 slug，概念详情和聚合目录必须能同时访问。
	if _, err := svc.Call(t.Context(), "upsert_concept", []byte(`{"concepts":[{"id":"tree","title":"树","level":"domain"}]}`), false); err != nil {
		t.Fatal(err)
	}
	detail := doReq("GET", "/api/v1/concepts/tree", nil, cookies, nil)
	var concept app.ConceptDetail
	if err := json.Unmarshal(detail.Body.Bytes(), &concept); err != nil || detail.Code != 200 || concept.ID != "tree" {
		t.Fatalf("读取 tree 概念 = %d %s", detail.Code, detail.Body)
	}
	treeRes := doReq("GET", "/api/v1/concept-tree", nil, cookies, nil)
	if treeRes.Code != http.StatusOK || !strings.Contains(treeRes.Body.String(), "kubernetes-pod") {
		t.Fatalf("concept tree = %d %s", treeRes.Code, treeRes.Body.String())
	}

	patchRes := doReq("PATCH", "/api/v1/web/settings", map[string]any{"allow_anonymous": true}, cookies, map[string]string{
		"Origin": "https://wiki.example.com",
	})
	if patchRes.Code != http.StatusOK {
		t.Fatalf("patch settings = %d %s", patchRes.Code, patchRes.Body.String())
	}

	// 6. 匿名模式行为：可读详情但 source.session_id/url 脱敏；写接口返回 403 READ_ONLY。
	anonDetail := doReq("GET", "/api/v1/sessions/"+sessionID, nil, nil, nil)
	if anonDetail.Code != http.StatusOK {
		t.Fatalf("anon get session = %d %s", anonDetail.Code, anonDetail.Body.String())
	}
	var detailObj map[string]any
	_ = json.Unmarshal(anonDetail.Body.Bytes(), &detailObj)
	srcObj, _ := detailObj["source"].(map[string]any)
	if srcObj["provider"] == "" || srcObj["session_id"] != nil || srcObj["url"] != nil {
		t.Fatalf("expected redacted source for anonymous, got %+v", srcObj)
	}

	// 管理员读取同条详情保留完整定位符。
	adminDetail := doReq("GET", "/api/v1/sessions/"+sessionID, nil, cookies, nil)
	var adminDetailObj map[string]any
	_ = json.Unmarshal(adminDetail.Body.Bytes(), &adminDetailObj)
	adminSrc, _ := adminDetailObj["source"].(map[string]any)
	if adminSrc["session_id"] == nil {
		t.Fatalf("expected full source for admin, got %+v", adminSrc)
	}

	anonWrite := doReq("POST", "/api/v1/concepts", map[string]any{"concepts": []any{}}, nil, map[string]string{
		"Origin": "https://wiki.example.com",
	})
	if anonWrite.Code != http.StatusForbidden || !strings.Contains(anonWrite.Body.String(), "READ_ONLY") {
		t.Fatalf("anon write = %d %s, want 403 READ_ONLY", anonWrite.Code, anonWrite.Body.String())
	}

	// 7. 设备列表、访问日志、安全审计日志均可见。
	sessList := doReq("GET", "/api/v1/auth/sessions", nil, cookies, nil)
	if sessList.Code != http.StatusOK || !strings.Contains(sessList.Body.String(), "203.0.113.55") {
		t.Fatalf("auth sessions = %d %s", sessList.Code, sessList.Body.String())
	}
	accLogs := doReq("GET", "/api/v1/web/logs/access?actor=anonymous", nil, cookies, nil)
	if accLogs.Code != http.StatusOK || !strings.Contains(accLogs.Body.String(), "/api/v1/sessions/"+sessionID) {
		t.Fatalf("access logs = %d %s", accLogs.Code, accLogs.Body.String())
	}
	authEvents := doReq("GET", "/api/v1/web/logs/auth", nil, cookies, nil)
	if authEvents.Code != http.StatusOK || !strings.Contains(authEvents.Body.String(), "login_fail") || !strings.Contains(authEvents.Body.String(), "settings_updated") {
		t.Fatalf("auth events = %d %s", authEvents.Code, authEvents.Body.String())
	}

	// 8. 退出登录立即在服务端作废旧 Cookie。
	logoutRes := doReq("POST", "/api/v1/auth/logout", nil, cookies, map[string]string{
		"Origin": "https://wiki.example.com",
	})
	if logoutRes.Code != http.StatusNoContent {
		t.Fatalf("logout = %d %s", logoutRes.Code, logoutRes.Body.String())
	}
	// 旧 Cookie 再访问管理接口必须 401。
	if rr := doReq("GET", "/api/v1/auth/sessions", nil, cookies, nil); rr.Code != http.StatusUnauthorized {
		t.Fatalf("replayed cookie after logout = %d, want 401", rr.Code)
	}
}

func TestLocalModeBootstrapAndConfigAdmin(t *testing.T) {
	svc, ws, dir := setupTestService(t)
	cfgPath := filepath.Join(dir, "config.toml")
	var initCfg config.Config
	initCfg.Mode = "local"
	initCfg.Storage.Path = filepath.Join(dir, "learningwiki.db")
	initCfg.Server.Listen = "127.0.0.1:8765"
	initCfg.Auth.Env = "LEARNINGWIKI_TOKEN"
	admin := &stubLocalAdmin{cfgPath: cfgPath, cfg: initCfg}

	h, err := NewHandler(Options{
		Caller:     svc,
		State:      ws,
		Mode:       "local",
		LocalMode:  true,
		LocalAdmin: admin,
	})
	if err != nil {
		t.Fatalf("NewHandler local: %v", err)
	}

	code, err := h.IssueBootstrapCode()
	if err != nil {
		t.Fatalf("IssueBootstrapCode: %v", err)
	}

	// 第一次兑换成功，签发非 Secure（纯回环 HTTP）但 HttpOnly 的 Cookie 并跳转首页。
	req := httptest.NewRequest("GET", "/auth/local?code="+code, nil)
	req.Host = "127.0.0.1:8766"
	req.RemoteAddr = "127.0.0.1:50000"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusFound || rr.Header().Get("Location") != "/" {
		t.Fatalf("bootstrap = %d loc=%q body=%s", rr.Code, rr.Header().Get("Location"), rr.Body.String())
	}
	cookies := rr.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].Secure {
		t.Fatalf("unexpected local cookie: %+v", cookies)
	}

	// 二次复用一次性码必须拒绝。
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req)
	if rr2.Code != http.StatusForbidden {
		t.Fatalf("reused bootstrap code = %d, want 403", rr2.Code)
	}

	// 使用本机 Cookie 访问本地 config、doctor、backup。
	docReq := httptest.NewRequest("GET", "/api/v1/local/doctor", nil)
	docReq.Host = "127.0.0.1:8766"
	docReq.RemoteAddr = "127.0.0.1:50000"
	docReq.AddCookie(cookies[0])
	docRR := httptest.NewRecorder()
	h.ServeHTTP(docRR, docReq)
	if docRR.Code != http.StatusOK || !strings.Contains(docRR.Body.String(), `"ok":true`) {
		t.Fatalf("local doctor = %d %s", docRR.Code, docRR.Body.String())
	}

	saveBody := bytes.NewBufferString(`{"mode":"local","storage":{"path":` + mustJSON(initCfg.Storage.Path) + `},"server":{"listen":"127.0.0.1:8765","trusted_proxies":["127.0.0.1"]},"auth":{"token_env":"LEARNINGWIKI_TOKEN"},"web":{"enabled":true}}`)
	saveReq := httptest.NewRequest("PUT", "/api/v1/local/config", saveBody)
	saveReq.Host = "127.0.0.1:8766"
	saveReq.RemoteAddr = "127.0.0.1:50000"
	saveReq.Header.Set("Origin", "http://127.0.0.1:8766")
	saveReq.Header.Set("Content-Type", "application/json")
	saveReq.AddCookie(cookies[0])
	saveRR := httptest.NewRecorder()
	h.ServeHTTP(saveRR, saveReq)
	if saveRR.Code != http.StatusOK || !admin.cfg.Web.Enabled {
		t.Fatalf("local save config = %d %s", saveRR.Code, saveRR.Body.String())
	}

	// 关键安全边界：本地 bootstrap 签出的 Cookie 绝不能被公网模式接受！
	pubHandler, err := NewHandler(Options{
		Caller:      svc,
		State:       ws,
		Mode:        "local",
		StaticToken: "lw_master_secret_1",
		PublicURL:   "https://wiki.example.com/mcp",
		LocalMode:   false,
	})
	if err != nil {
		t.Fatalf("NewHandler public: %v", err)
	}
	replayReq := httptest.NewRequest("GET", "/api/v1/auth/sessions", nil)
	replayReq.Host = "wiki.example.com"
	replayReq.RemoteAddr = "127.0.0.1:50001"
	replayReq.AddCookie(cookies[0])
	replayRR := httptest.NewRecorder()
	pubHandler.ServeHTTP(replayRR, replayReq)
	if replayRR.Code != http.StatusUnauthorized {
		t.Fatalf("local session cookie accepted by public mode! status = %d", replayRR.Code)
	}
}

func mustJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestWebEdgeCasesRotationRateLimitAndEndpoints(t *testing.T) {
	svc, ws, _ := setupTestService(t)
	now := time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC)

	// 1. 纯 OAuth 无静态 Token 模式：登录返回 503 AUTH_NOT_CONFIGURED，meta 标记 can_login=false。
	hNoToken, err := NewHandler(Options{
		Caller: svc,
		State:  ws,
		Mode:   "local",
		Now:    func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewHandler no token: %v", err)
	}
	reqMeta := httptest.NewRequest("GET", "/api/v1/meta", nil)
	reqMeta.Host = "wiki.example.com"
	rrMeta := httptest.NewRecorder()
	hNoToken.ServeHTTP(rrMeta, reqMeta)
	if rrMeta.Code != http.StatusOK || !strings.Contains(rrMeta.Body.String(), `"can_login":false`) {
		t.Fatalf("meta no token = %d %s", rrMeta.Code, rrMeta.Body.String())
	}
	reqLogin503 := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"token":"abc"}`))
	reqLogin503.Host = "wiki.example.com"
	reqLogin503.Header.Set("Content-Type", "application/json")
	rrLogin503 := httptest.NewRecorder()
	hNoToken.ServeHTTP(rrLogin503, reqLogin503)
	if rrLogin503.Code != http.StatusServiceUnavailable || !strings.Contains(rrLogin503.Body.String(), "AUTH_NOT_CONFIGURED") {
		t.Fatalf("login 503 = %d %s", rrLogin503.Code, rrLogin503.Body.String())
	}

	// 2. 登录限流（同 IP 每分钟最多 5 次尝试，第 6 次返回 429）。
	h1, err := NewHandler(Options{
		Caller:      svc,
		State:       ws,
		Mode:        "local",
		StaticToken: "lw_token_v1",
		Now:         func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewHandler v1: %v", err)
	}
	for i := 0; i < 5; i++ {
		r := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"token":"bad"}`))
		r.Host = "wiki.example.com"
		r.RemoteAddr = "198.51.100.77:12345"
		r.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		h1.ServeHTTP(rr, r)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, rr.Code)
		}
	}
	r6 := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"token":"bad"}`))
	r6.Host = "wiki.example.com"
	r6.RemoteAddr = "198.51.100.77:12345"
	r6.Header.Set("Content-Type", "application/json")
	rr6 := httptest.NewRecorder()
	h1.ServeHTTP(rr6, r6)
	if rr6.Code != http.StatusTooManyRequests || rr6.Header().Get("Retry-After") == "" {
		t.Fatalf("attempt 6 = %d retry=%q", rr6.Code, rr6.Header().Get("Retry-After"))
	}

	// 3. 另一 IP 登录成功，验证自定义接缝：RawBody 透传写入、踢掉自身清 Cookie、主密钥轮换自动失效。
	rLogin := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"token":"lw_token_v1"}`))
	rLogin.Host = "wiki.example.com"
	rLogin.RemoteAddr = "198.51.100.88:12345"
	rLogin.Header.Set("Content-Type", "application/json")
	rrLogin := httptest.NewRecorder()
	h1.ServeHTTP(rrLogin, rLogin)
	if rrLogin.Code != http.StatusOK {
		t.Fatalf("login v1 = %d %s", rrLogin.Code, rrLogin.Body.String())
	}
	var loginPayload struct {
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(rrLogin.Body.Bytes(), &loginPayload)
	cookie := rrLogin.Result().Cookies()[0]

	// 验证 Huma RawBody 透传给共享 JSON Schema 校验引擎（成功路径 + 未知键拒绝转成 Problem）。
	conceptBody := `{"concepts":[{"id":"go-testing","title":"Go 测试工程","level":"topic","parent_ids":["kubernetes"]}]}`
	rWrite := httptest.NewRequest("POST", "/api/v1/concepts", strings.NewReader(conceptBody))
	rWrite.Host = "wiki.example.com"
	rWrite.Header.Set("Content-Type", "application/json")
	rWrite.AddCookie(cookie)
	rrWrite := httptest.NewRecorder()
	h1.ServeHTTP(rrWrite, rWrite)
	if rrWrite.Code != http.StatusOK || !strings.Contains(rrWrite.Body.String(), `"created"`) {
		t.Fatalf("raw body upsert_concept = %d %s", rrWrite.Code, rrWrite.Body.String())
	}

	// 验证 Huma 参数校验错误通过自定义 NewError 转成统一 domain.Problem 契约。
	rBadQuery := httptest.NewRequest("GET", "/api/v1/sessions?limit=999", nil)
	rBadQuery.Host = "wiki.example.com"
	rBadQuery.AddCookie(cookie)
	rrBadQuery := httptest.NewRecorder()
	h1.ServeHTTP(rrBadQuery, rBadQuery)
	if rrBadQuery.Code != http.StatusUnprocessableEntity || !strings.Contains(rrBadQuery.Body.String(), `"code":"INVALID_INPUT"`) || !strings.Contains(rrBadQuery.Body.String(), `"field":"limit"`) {
		t.Fatalf("huma validation error = %d %s", rrBadQuery.Code, rrBadQuery.Body.String())
	}

	// 验证踢掉当前会话自身时，服务端删除记录并同步下发 Max-Age=-1 清空 Cookie。
	rKickSelf := httptest.NewRequest("DELETE", "/api/v1/auth/sessions/"+loginPayload.SessionID, nil)
	rKickSelf.Host = "wiki.example.com"
	rKickSelf.AddCookie(cookie)
	rrKickSelf := httptest.NewRecorder()
	h1.ServeHTTP(rrKickSelf, rKickSelf)
	if rrKickSelf.Code != http.StatusNoContent {
		t.Fatalf("kick self = %d %s", rrKickSelf.Code, rrKickSelf.Body.String())
	}
	cleared := rrKickSelf.Result().Cookies()
	if len(cleared) != 1 || cleared[0].MaxAge >= 0 {
		t.Fatalf("expected clear cookie when revoking self, got %+v", cleared)
	}

	// 重新登录一条新会话，验证更换主静态 Token 后旧会话 Cookie 自动失效。
	rLogin2 := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"token":"lw_token_v1"}`))
	rLogin2.Host = "wiki.example.com"
	rLogin2.RemoteAddr = "198.51.100.89:12345"
	rLogin2.Header.Set("Content-Type", "application/json")
	rrLogin2 := httptest.NewRecorder()
	h1.ServeHTTP(rrLogin2, rLogin2)
	if rrLogin2.Code != http.StatusOK {
		t.Fatalf("login2 = %d %s", rrLogin2.Code, rrLogin2.Body.String())
	}
	cookie2 := rrLogin2.Result().Cookies()[0]

	h2, err := NewHandler(Options{
		Caller:      svc,
		State:       ws,
		Mode:        "local",
		StaticToken: "lw_token_v2_rotated",
		Now:         func() time.Time { return now.Add(time.Minute) },
	})
	if err != nil {
		t.Fatalf("NewHandler v2: %v", err)
	}
	rAfter := httptest.NewRequest("GET", "/api/v1/auth/sessions", nil)
	rAfter.Host = "wiki.example.com"
	rAfter.AddCookie(cookie2)
	rrAfter := httptest.NewRecorder()
	h2.ServeHTTP(rrAfter, rAfter)
	if rrAfter.Code != http.StatusUnauthorized {
		t.Fatalf("rotated master token should invalidate session, got %d", rrAfter.Code)
	}
}

func TestDocsGuardOpenAPISyncAndPanicRecovery(t *testing.T) {
	svc, ws, _ := setupTestService(t)

	// 1. 公网模式未登录时禁止访问 /docs 与 /openapi.json，登录后放行。
	pub, err := NewHandler(Options{
		Caller:      svc,
		State:       ws,
		Mode:        "local",
		StaticToken: "lw_docs_secret",
		LocalMode:   false,
	})
	if err != nil {
		t.Fatalf("NewHandler public: %v", err)
	}
	for _, p := range []string{"/docs", "/openapi.json"} {
		r := httptest.NewRequest("GET", p, nil)
		r.Host = "wiki.example.com"
		rr := httptest.NewRecorder()
		pub.ServeHTTP(rr, r)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("public unauthenticated GET %s = %d, want 401", p, rr.Code)
		}
	}

	loginReq := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"token":"lw_docs_secret"}`))
	loginReq.Host = "wiki.example.com"
	loginReq.Header.Set("Content-Type", "application/json")
	loginRR := httptest.NewRecorder()
	pub.ServeHTTP(loginRR, loginReq)
	if loginRR.Code != http.StatusOK {
		t.Fatalf("login = %d %s", loginRR.Code, loginRR.Body.String())
	}
	cookie := loginRR.Result().Cookies()[0]
	for _, p := range []string{"/docs", "/openapi.json"} {
		r := httptest.NewRequest("GET", p, nil)
		r.Host = "wiki.example.com"
		r.AddCookie(cookie)
		rr := httptest.NewRecorder()
		pub.ServeHTTP(rr, r)
		if rr.Code != http.StatusOK {
			t.Fatalf("public authenticated GET %s = %d", p, rr.Code)
		}
	}

	// 2. 本机模式直接放行 /docs 与 /openapi.json。
	local, err := NewHandler(Options{
		Caller:    svc,
		State:     ws,
		Mode:      "local",
		LocalMode: true,
	})
	if err != nil {
		t.Fatalf("NewHandler local: %v", err)
	}
	rLocalDocs := httptest.NewRequest("GET", "/openapi.json", nil)
	rLocalDocs.Host = "127.0.0.1:8766"
	rrLocalDocs := httptest.NewRecorder()
	local.ServeHTTP(rrLocalDocs, rLocalDocs)
	if rrLocalDocs.Code != http.StatusOK || !strings.Contains(rrLocalDocs.Body.String(), `"3.1.0"`) {
		t.Fatalf("local GET /openapi.json = %d", rrLocalDocs.Code)
	}

	// 3. 校验 docs/openapi.json 与代码生成的 OpenAPI 3.1 规范保持同步（防文档漂移），
	//    同时断言写入请求体的 #/$defs 引用已完整展开且核心有限枚举未退化为普通 string。
	generated, err := ExportOpenAPI(true)
	if err != nil {
		t.Fatalf("ExportOpenAPI: %v", err)
	}
	checkedIn, err := os.ReadFile("../../docs/openapi.json")
	if err != nil {
		t.Fatalf("read docs/openapi.json: %v", err)
	}
	if !bytes.Equal(bytes.TrimSpace(generated), bytes.TrimSpace(checkedIn)) {
		t.Fatal("docs/openapi.json 已与代码漂移，请运行 make openapi 更新")
	}
	assertOpenAPIContract(t, generated)

	// 验证 query 数组枚举参数在运行时同时支持重复传参（status=a&status=b）与拒绝非法枚举。
	// 先写入一条含 partial 疑惑的会话，按 unresolved + partial 重复传参必须命中第二项。
	doubtSeed := `{"title":"验证重复状态筛选","source":{"provider":"codex"},"recap":"验证多状态查询参数解析。","ai_covered_range":["参数解析"],"user_focus_range":["多值筛选"],"user_expressions":[],"doubts":[{"id":"d1","point":"多值 status 是否全部生效？","status":"partial"}],"concepts":[{"id":"kubernetes-pod"}]}`
	if _, err := svc.Call(t.Context(), "upsert_session", []byte(doubtSeed), false); err != nil {
		t.Fatalf("seed doubt session: %v", err)
	}
	rDoubtAuthOK := httptest.NewRequest("GET", "/api/v1/doubts?status=unresolved&status=partial", nil)
	rDoubtAuthOK.Host = "wiki.example.com"
	rDoubtAuthOK.AddCookie(cookie)
	rrDoubtAuthOK := httptest.NewRecorder()
	pub.ServeHTTP(rrDoubtAuthOK, rDoubtAuthOK)
	if rrDoubtAuthOK.Code != http.StatusOK || !strings.Contains(rrDoubtAuthOK.Body.String(), `"status":"partial"`) {
		t.Fatalf("doubts valid repeated statuses = %d %s", rrDoubtAuthOK.Code, rrDoubtAuthOK.Body.String())
	}
	rDoubtAuthBad := httptest.NewRequest("GET", "/api/v1/doubts?status=bogus", nil)
	rDoubtAuthBad.Host = "wiki.example.com"
	rDoubtAuthBad.AddCookie(cookie)
	rrDoubtAuthBad := httptest.NewRecorder()
	pub.ServeHTTP(rrDoubtAuthBad, rDoubtAuthBad)
	if rrDoubtAuthBad.Code != http.StatusUnprocessableEntity || !strings.Contains(rrDoubtAuthBad.Body.String(), `"code":"INVALID_INPUT"`) {
		t.Fatalf("doubts invalid status = %d %s", rrDoubtAuthBad.Code, rrDoubtAuthBad.Body.String())
	}

	// 4. Panic Recovery 中间件兜底返回 500 INTERNAL_ERROR JSON，不崩溃进程。
	panicCaller := panicCallerFunc(func(context.Context, string, json.RawMessage, bool) (any, error) {
		panic("boom")
	})
	hPanic, err := NewHandler(Options{
		Caller:      panicCaller,
		State:       ws,
		Mode:        "local",
		StaticToken: "lw_docs_secret",
		LocalMode:   true,
	})
	if err != nil {
		t.Fatalf("NewHandler panic: %v", err)
	}
	rPanic := httptest.NewRequest("GET", "/api/v1/sessions", nil)
	rPanic.Host = "127.0.0.1:8766"
	rPanic.AddCookie(cookie)
	rrPanic := httptest.NewRecorder()
	hPanic.ServeHTTP(rrPanic, rPanic)
	if rrPanic.Code != http.StatusInternalServerError || !strings.Contains(rrPanic.Body.String(), "INTERNAL_ERROR") {
		t.Fatalf("panic recovery = %d %s", rrPanic.Code, rrPanic.Body.String())
	}

	// 5. 静态资源缓存头与 SPA 历史路由回退。
	staticFS := fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><html><body>SPA</body></html>")},
		"assets/app-abc123.js": {Data: []byte("console.log('ok');")},
	}
	hStatic, err := NewHandler(Options{
		Caller:    svc,
		State:     ws,
		Mode:      "local",
		LocalMode: true,
		StaticFS:  staticFS,
	})
	if err != nil {
		t.Fatalf("NewHandler static: %v", err)
	}
	rAsset := httptest.NewRequest("GET", "/assets/app-abc123.js", nil)
	rAsset.Host = "127.0.0.1:8766"
	rrAsset := httptest.NewRecorder()
	hStatic.ServeHTTP(rrAsset, rAsset)
	if rrAsset.Code != http.StatusOK || !strings.Contains(rrAsset.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset response = %d cache=%q", rrAsset.Code, rrAsset.Header().Get("Cache-Control"))
	}
	rSPA := httptest.NewRequest("GET", "/sessions/s-123", nil)
	rSPA.Host = "127.0.0.1:8766"
	rrSPA := httptest.NewRecorder()
	hStatic.ServeHTTP(rrSPA, rSPA)
	if rrSPA.Code != http.StatusOK || rrSPA.Header().Get("Cache-Control") != "no-cache" || !strings.Contains(rrSPA.Body.String(), "SPA") {
		t.Fatalf("spa fallback = %d cache=%q body=%s", rrSPA.Code, rrSPA.Header().Get("Cache-Control"), rrSPA.Body.String())
	}
}

type panicCallerFunc func(context.Context, string, json.RawMessage, bool) (any, error)

func (f panicCallerFunc) Call(ctx context.Context, name string, args json.RawMessage, dry bool) (any, error) {
	return f(ctx, name, args, dry)
}

func assertOpenAPIContract(t *testing.T, raw []byte) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal openapi: %v", err)
	}
	paths, _ := doc["paths"].(map[string]any)

	checkPostItems := func(path string, fields ...string) {
		t.Helper()
		op, _ := paths[path].(map[string]any)["post"].(map[string]any)
		reqBody, _ := op["requestBody"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)
		props, _ := reqBody["schema"].(map[string]any)["properties"].(map[string]any)
		for _, field := range fields {
			items, _ := props[field].(map[string]any)["items"].(map[string]any)
			itemProps, _ := items["properties"].(map[string]any)
			if len(itemProps) == 0 {
				t.Fatalf("POST %s.%s.items 未展开对象属性: %+v", path, field, items)
			}
		}
	}
	checkPostItems("/api/v1/sessions", "user_expressions", "doubts", "new_concepts", "concepts")
	checkPostItems("/api/v1/concepts", "concepts")

	schemas, _ := doc["components"].(map[string]any)["schemas"].(map[string]any)
	wantEnums := map[string]string{
		"Expression":     "kind",
		"Doubt":          "status",
		"ConceptSummary": "level",
		"ConceptDetail":  "level",
		"Thought":        "kind",
		"ChangeResult":   "action",
		"AccessLog":      "actor",
		"AuthEvent":      "event",
		"MetaBody":       "mode",
		"DoctorResult":   "mode",
		"Config":         "mode",
		"LogConfig":      "level",
	}
	for schemaName, propName := range wantEnums {
		props, _ := schemas[schemaName].(map[string]any)["properties"].(map[string]any)
		enumVals, _ := props[propName].(map[string]any)["enum"].([]any)
		if len(enumVals) == 0 {
			t.Fatalf("components.schemas.%s.%s 缺少 enum 约束", schemaName, propName)
		}
	}
}

func TestWebLoggingPanicWideEventAndProxyRequestID(t *testing.T) {
	svc, ws, _ := setupTestService(t)
	now := time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC)

	var logBuf bytes.Buffer
	logger, err := logging.New(&logBuf, logging.Options{Level: "info", Format: "json"})
	if err != nil {
		t.Fatal(err)
	}
	trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}

	// 1. 本机一次性登录码兑换不应把 ?code= 泄露到日志中，且受信任反代传入的 X-Request-Id 应被复用。
	hLocal, err := NewHandler(Options{
		Caller:         svc,
		State:          ws,
		Mode:           "local",
		TrustedProxies: trusted,
		LocalMode:      true,
		Logger:         logger.With("component", "web"),
		Now:            func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	code, err := hLocal.IssueBootstrapCode()
	if err != nil {
		t.Fatal(err)
	}
	rBoot := httptest.NewRequest("GET", "/auth/local?code="+code, nil)
	rBoot.Host = "127.0.0.1:8766"
	rBoot.RemoteAddr = "127.0.0.1:50000"
	rBoot.Header.Set("X-Request-Id", "trusted-req-001")
	rrBoot := httptest.NewRecorder()
	hLocal.ServeHTTP(rrBoot, rBoot)
	if rrBoot.Code != http.StatusFound {
		t.Fatalf("bootstrap = %d", rrBoot.Code)
	}
	if got := rrBoot.Header().Get("X-Request-Id"); got != "trusted-req-001" {
		t.Fatalf("X-Request-Id = %q, want trusted-req-001", got)
	}
	var sessionCookie *http.Cookie
	for _, c := range rrBoot.Result().Cookies() {
		if c.Name == sessionCookieName {
			sessionCookie = c
		}
	}
	if sessionCookie == nil {
		t.Fatal("missing session cookie")
	}

	// 2. 非受信任来源伪造的 X-Request-Id 必须忽略并重新生成。
	rUntrusted := httptest.NewRequest("GET", "/api/v1/meta", nil)
	rUntrusted.Host = "127.0.0.1:8766"
	rUntrusted.RemoteAddr = "198.51.100.7:50001"
	rUntrusted.Header.Set("X-Request-Id", "spoofed-req-999")
	rrUntrusted := httptest.NewRecorder()
	hLocal.ServeHTTP(rrUntrusted, rUntrusted)
	if got := rrUntrusted.Header().Get("X-Request-Id"); got == "" || got == "spoofed-req-999" {
		t.Fatalf("untrusted X-Request-Id should be replaced, got %q", got)
	}

	// 3. Handler 发生 panic 时：内层 recovery 打 panic ERROR，外层仍必须补出 status=500 且带同 request_id 与 route 的宽事件。
	panicCaller := panicCallerFunc(func(context.Context, string, json.RawMessage, bool) (any, error) {
		panic("boom-in-handler")
	})
	hPanic, err := NewHandler(Options{
		Caller:         panicCaller,
		State:          ws,
		Mode:           "local",
		TrustedProxies: trusted,
		LocalMode:      true,
		Logger:         logger.With("component", "web"),
		Now:            func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	rPanic := httptest.NewRequest("GET", "/api/v1/sessions", nil)
	rPanic.Host = "127.0.0.1:8766"
	rPanic.RemoteAddr = "127.0.0.1:50002"
	rPanic.Header.Set("X-Request-Id", "panic-req-00001")
	rPanic.AddCookie(sessionCookie)
	rrPanic := httptest.NewRecorder()
	hPanic.ServeHTTP(rrPanic, rPanic)
	if rrPanic.Code != http.StatusInternalServerError {
		t.Fatalf("panic status = %d, want 500", rrPanic.Code)
	}

	rawLogs := logBuf.String()
	for _, forbidden := range []string{code, sessionCookie.Value} {
		if strings.Contains(rawLogs, forbidden) {
			t.Fatalf("secret %q leaked in web logs:\n%s", forbidden, rawLogs)
		}
	}

	var sawPanicErr, sawPanicWideEvent, sawMetaRoute bool
	for _, line := range strings.Split(strings.TrimSpace(rawLogs), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("invalid json log %q: %v", line, err)
		}
		switch entry["msg"] {
		case "http handler panic recovered":
			if entry["level"] == "ERROR" && entry["request_id"] == "panic-req-00001" && entry["panic"] == "boom-in-handler" {
				sawPanicErr = true
			}
		case "web request":
			if entry["request_id"] == "panic-req-00001" && entry["level"] == "ERROR" && entry["status"] == float64(500) && entry["route"] == "/api/v1/sessions" {
				sawPanicWideEvent = true
			}
			if entry["path"] == "/api/v1/meta" && entry["route"] == "/api/v1/meta" {
				sawMetaRoute = true
			}
		}
	}
	if !sawPanicErr || !sawPanicWideEvent || !sawMetaRoute {
		t.Fatalf("missing expected web log entries: panicErr=%v panicWide=%v metaRoute=%v\nlogs:\n%s",
			sawPanicErr, sawPanicWideEvent, sawMetaRoute, rawLogs)
	}
}

func TestSystemUpdateDisabledReturnsServiceUnavailable(t *testing.T) {
	svc, ws, _ := setupTestService(t)
	h, err := NewHandler(Options{
		Caller:      svc,
		State:       ws,
		Mode:        "local",
		StaticToken: "lw_update_disabled_secret",
	})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}

	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"token":"lw_update_disabled_secret"}`))
	loginReq.Host = "wiki.example.com"
	loginReq.Header.Set("Content-Type", "application/json")
	loginRR := httptest.NewRecorder()
	h.ServeHTTP(loginRR, loginReq)
	if loginRR.Code != http.StatusOK {
		t.Fatalf("login = %d %s", loginRR.Code, loginRR.Body.String())
	}
	cookie := loginRR.Result().Cookies()[0]

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/system/update"},
		{http.MethodPost, "/api/v1/system/update/check"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Host = "wiki.example.com"
		req.AddCookie(cookie)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		var p domain.Problem
		if err := json.Unmarshal(rr.Body.Bytes(), &p); err != nil {
			t.Fatalf("%s %s invalid json: %v (%s)", tc.method, tc.path, err, rr.Body.String())
		}
		if rr.Code != http.StatusServiceUnavailable || p.Code != "SERVICE_UNAVAILABLE" {
			t.Fatalf("%s %s = %d %+v, want 503 SERVICE_UNAVAILABLE", tc.method, tc.path, rr.Code, p)
		}
	}
}

func TestCheckOriginAndHost(t *testing.T) {
	cases := []struct {
		name         string
		forceSecure  bool
		publicOrigin string
		tls          bool
		host         string
		origins      []string
		wantAllowed  bool
	}{
		{
			name:        "tls allows https origin",
			tls:         true,
			host:        "wiki.example.com",
			origins:     []string{"https://wiki.example.com"},
			wantAllowed: true,
		},
		{
			name:        "tls rejects downgraded http origin even without force secure cookie",
			tls:         true,
			host:        "wiki.example.com",
			origins:     []string{"http://wiki.example.com"},
			wantAllowed: false,
		},
		{
			name:        "plain http allows http origin",
			host:        "127.0.0.1:8766",
			origins:     []string{"http://127.0.0.1:8766"},
			wantAllowed: true,
		},
		{
			name:        "plain http rejects https origin without matching public url",
			host:        "127.0.0.1:8766",
			origins:     []string{"https://127.0.0.1:8766"},
			wantAllowed: false,
		},
		{
			name:        "force secure rejects http origin",
			forceSecure: true,
			host:        "wiki.example.com",
			origins:     []string{"http://wiki.example.com"},
			wantAllowed: false,
		},
		{
			name:         "public origin allowed behind reverse proxy",
			forceSecure:  true,
			publicOrigin: "https://public.example.com",
			host:         "127.0.0.1:8765",
			origins:      []string{"https://public.example.com"},
			wantAllowed:  true,
		},
		{
			name:        "multiple origins rejected",
			host:        "127.0.0.1:8766",
			origins:     []string{"http://127.0.0.1:8766", "http://127.0.0.1:8766"},
			wantAllowed: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := &Handler{
				opts:         Options{ForceSecureCookie: tc.forceSecure},
				publicOrigin: tc.publicOrigin,
			}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
			req.Host = tc.host
			if tc.tls {
				req.TLS = &tls.ConnectionState{}
			}
			for _, origin := range tc.origins {
				req.Header.Add("Origin", origin)
			}
			err := h.checkOriginAndHost(req)
			if (err == nil) != tc.wantAllowed {
				t.Fatalf("checkOriginAndHost() err = %v, wantAllowed = %v", err, tc.wantAllowed)
			}
		})
	}
}
