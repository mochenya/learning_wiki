package transport

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/time/rate"

	"learningwiki/internal/config"
	"learningwiki/internal/logging"
	"learningwiki/internal/webstate"
)

// OAuthSnapshot 是管理页面可见的配置与验签状态，不含静态凭据。
type OAuthSnapshot struct {
	Config             config.OAuthConfig `json:"config"`
	Revision           int64              `json:"revision" doc:"写入或恢复时必须提供该版本"`
	Source             string             `json:"source" enum:"file,web"`
	PublicURL          string             `json:"public_url"`
	StaticTokenEnabled bool               `json:"static_token_enabled"`
	Status             OAuthStatus        `json:"status"`
}

type oauthRuntime struct {
	snapshot OAuthSnapshot
	handler  http.Handler
	keys     *signingKeys
	cancel   context.CancelFunc
	active   sync.WaitGroup
}

// OAuthManager 串行构建配置，用短锁一起切换 MCP 鉴权和发现路由。
type OAuthManager struct {
	state   *webstate.Store
	file    config.OAuthConfig
	opts    HTTPOptions
	server  *mcp.Server
	ctx     context.Context
	limiter *rate.Limiter
	update  sync.Mutex
	mu      sync.Mutex
	current *oauthRuntime
}

// NewOAuthManager 在读取静态凭据之前解析动态覆盖。file 为进程启动时的文件配置。
func NewOAuthManager(ctx context.Context, state *webstate.Store, file config.OAuthConfig) (*OAuthManager, error) {
	override, rev, err := state.OAuth(ctx)
	if err != nil {
		return nil, err
	}
	snapshot := OAuthSnapshot{Config: file, Revision: rev, Source: "file"}
	if override != nil {
		snapshot.Config = *override
		snapshot.Source = "web"
	}
	return &OAuthManager{state: state, file: file, current: &oauthRuntime{snapshot: snapshot}, limiter: rate.NewLimiter(rate.Every(3*time.Second), 6)}, nil
}

// Current 返回当前版本及最近一次公钥刷新状态。
func (m *OAuthManager) Current() OAuthSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.current.snapshot
	if m.current.keys != nil {
		s.Status = m.current.keys.snapshot()
	}
	return s
}

// ServeHTTP 在请求结束前保留所用版本，避免切换时中断在途验签。
func (m *OAuthManager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	runtime := m.current
	runtime.active.Add(1)
	m.mu.Unlock()
	defer runtime.active.Done()
	runtime.handler.ServeHTTP(w, r)
}

// Start 在接受请求前初始化常驻服务的鉴权及发现端点。
func (m *OAuthManager) Start(ctx context.Context, server *mcp.Server, opts HTTPOptions) error {
	m.ctx, m.server, m.opts = ctx, server, opts
	s := m.Current()
	next, err := m.build(ctx, s)
	if err != nil {
		if opts.StaticToken == "" || !s.Config.Enabled || opts.WebHandler == nil {
			return err
		}
		// IdP 临时不可用时保留管理员修复入口，拒绝所有 OAuth 请求。
		logging.EnsureContextHandler(opts.Logger).Warn("OAuth 初始化失败，仅接受静态令牌")
		opts.OAuth = config.OAuthConfig{}
		h, e := NewHTTPHandler(ctx, server, opts)
		if e != nil {
			return e
		}
		s.Status.State = "unavailable"
		s.PublicURL = opts.PublicURL
		s.StaticTokenEnabled = true
		next = &oauthRuntime{snapshot: s, handler: h, cancel: func() {}}
	}
	m.current = next
	return nil
}

// ErrOAuthSave 表示状态库写入失败。
var ErrOAuthSave = errors.New("无法保存 OAuth 配置")

// ErrOAuthLimited 表示短时间内发起过多网络检查。
var ErrOAuthLimited = errors.New("请求过于频繁，请稍后重试")

var oauthConfigErrorReplacer = strings.NewReplacer(
	"server.public_url", "MCP 公开地址",
	"auth.oauth.issuer", "授权服务器地址",
	"auth.oauth.jwks_url", "公钥地址",
	"auth.oauth.allowed_subjects", "允许访问的用户",
	"auth.oauth.required_scopes", "必需权限",
)

func (m *OAuthManager) prepare(ctx context.Context, cfg config.OAuthConfig, source string, p *OAuthProbe) (*jwtVerifier, error) {
	start := time.Now()
	var c config.Config
	c.Server.PublicURL = m.opts.PublicURL
	c.Auth.OAuth = cfg
	err := c.CheckOAuth()
	if !cfg.Enabled && m.opts.StaticToken == "" {
		err = errors.New("关闭 OAuth 前必须配置静态令牌")
	}
	client := m.opts.HTTPClient
	if source == "web" && client == nil && err == nil {
		client = publicOAuthClient
		if cfg.Enabled && (!strings.HasPrefix(cfg.Issuer, "https://") || cfg.JWKSURL != "" && !strings.HasPrefix(cfg.JWKSURL, "https://")) {
			err = errors.New("在线管理只允许公网 HTTPS 授权服务器和公钥地址")
		}
	}
	if err != nil {
		err = errors.New(oauthConfigErrorReplacer.Replace(err.Error()))
		p.step("config", "failed", err.Error(), start)
		return nil, err
	}
	p.step("config", "passed", "", start)
	if !cfg.Enabled {
		return nil, nil
	}
	return newJWTVerifier(ctx, m.opts.PublicURL, cfg, client, logging.EnsureContextHandler(m.opts.Logger).With("component", "oauth"), p)
}

// Probe 使用临时缓存测试草稿，结束时停止刷新任务。
func (m *OAuthManager) Probe(ctx context.Context, cfg config.OAuthConfig) (OAuthProbe, error) {
	var p OAuthProbe
	if !m.limiter.Allow() {
		return p, ErrOAuthLimited
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	start := time.Now()
	cfg.Enabled = true
	_, err := m.prepare(ctx, cfg, "web", &p)
	p.OK = err == nil
	p.DurationMS = time.Since(start).Milliseconds()
	return p, nil
}

func (m *OAuthManager) build(request context.Context, s OAuthSnapshot) (*oauthRuntime, error) {
	ctx, cancel := context.WithCancel(m.ctx)
	// 初始化阶段跟随提交请求，发布后只跟随进程生命周期。
	stop := context.AfterFunc(request, cancel)
	v, err := m.prepare(ctx, s.Config, s.Source, &OAuthProbe{})
	if !stop() || request.Err() != nil {
		err = request.Err()
	}
	if err != nil {
		cancel()
		return nil, err
	}
	opts := m.opts
	opts.OAuth = s.Config
	h, err := buildHTTPHandler(m.server, opts, v)
	if err != nil {
		cancel()
		return nil, err
	}
	s.PublicURL = opts.PublicURL
	s.StaticTokenEnabled = opts.StaticToken != ""
	var keys *signingKeys
	if v != nil {
		// Current() 每次仍会读取 keys 的实时快照，此处先写入初始状态以避免快照误呈现 disabled。
		s.Status = v.keys.snapshot()
		keys = v.keys
	} else {
		s.Status = OAuthStatus{State: "disabled"}
	}
	return &oauthRuntime{snapshot: s, handler: h, keys: keys, cancel: cancel}, nil
}

// Apply 先构建候选，持久化成功后才切换。nil 恢复启动时的文件配置。
func (m *OAuthManager) Apply(ctx context.Context, cfg *config.OAuthConfig, revision int64) (OAuthSnapshot, error) {
	m.update.Lock()
	defer m.update.Unlock()
	var empty OAuthSnapshot
	if m.Current().Revision != revision {
		return empty, webstate.ErrOAuthConflict
	}
	if !m.limiter.Allow() {
		return empty, ErrOAuthLimited
	}
	s := OAuthSnapshot{Revision: revision + 1, Config: m.file, Source: "file"}
	if cfg != nil {
		s.Config = *cfg
		s.Source = "web"
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	next, err := m.build(ctx, s)
	if err != nil {
		return empty, err
	}
	if err = m.state.SaveOAuth(ctx, cfg, revision); err != nil {
		next.cancel()
		if errors.Is(err, webstate.ErrOAuthConflict) {
			return empty, err
		}
		return empty, ErrOAuthSave
	}
	m.mu.Lock()
	old := m.current
	m.current = next
	m.mu.Unlock()
	go func() { old.active.Wait(); old.cancel() }()
	return m.Current(), nil
}
