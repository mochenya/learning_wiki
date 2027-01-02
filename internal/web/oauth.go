package web

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"learningwiki/internal/config"
	"learningwiki/internal/domain"
	"learningwiki/internal/transport"
	"learningwiki/internal/webstate"
)

type oauthTestInput struct{ Body config.OAuthConfig }

// OAuthReplacement 要求显式选择开关，避免缺省值意外关闭鉴权。
type OAuthReplacement struct {
	Enabled         bool     `json:"enabled" doc:"关闭后其余配置仍会保存"`
	Issuer          string   `json:"issuer,omitempty"`
	JWKSURL         string   `json:"jwks_url,omitempty" doc:"留空自动发现"`
	AllowedSubjects []string `json:"allowed_subjects,omitempty" doc:"启用时至少一个用户标识"`
	RequiredScopes  []string `json:"required_scopes,omitempty" doc:"令牌必须同时包含的权限"`
}

type oauthSaveInput struct {
	Token string `header:"X-Admin-Token" required:"true" doc:"再次确认管理员访问密钥"`
	Body  struct {
		Revision int64            `json:"revision" minimum:"0"`
		Config   OAuthReplacement `json:"config"`
	}
}
type oauthResetInput struct {
	Token    string `header:"X-Admin-Token" required:"true" doc:"再次确认管理员访问密钥"`
	Revision int64  `query:"revision" required:"true" minimum:"0"`
}

func (h *Handler) registerOAuth(group huma.API) {
	op := func(id, method, path, title, desc string) huma.Operation {
		codes := []int{http.StatusUnauthorized, http.StatusForbidden}
		if method != http.MethodGet {
			codes = append(codes, http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusTooManyRequests)
		}
		if method == http.MethodPut || method == http.MethodDelete {
			codes = append(codes, http.StatusConflict, http.StatusInternalServerError)
		}
		return huma.Operation{
			OperationID: id, Method: method, Path: "/web/oauth" + path,
			Summary: title, Description: desc, Tags: []string{"Settings"},
			MaxBodyBytes: 64 << 10, Errors: codes,
		}
	}
	huma.Register(group, op("get-oauth", http.MethodGet, "", "读取 MCP OAuth 配置", "返回配置来源、版本与公钥缓存状态。"), h.getOAuth)
	huma.Register(group, op("probe-oauth", http.MethodPost, "/test", "测试 MCP OAuth 连接", "按启用状态测试草稿，手动指定公钥地址时跳过发现，不保存。"), h.probeOAuth)
	huma.Register(group, op("save-oauth", http.MethodPut, "", "保存并应用 MCP OAuth 配置", "复核密钥后按版本替换整组配置，失败保留当前鉴权。"), h.saveOAuth)
	huma.Register(group, op("reset-oauth", http.MethodDelete, "", "恢复 MCP OAuth 文件配置", "复核密钥并重新验证启动时读取的文件配置，成功后清除覆盖。"), h.resetOAuth)
}

func (h *Handler) getOAuth(ctx context.Context, _ *struct{}) (*bodyOutput[transport.OAuthSnapshot], error) {
	if h.opts.OAuthManager == nil {
		return nil, h.toHumaError(ctx, &domain.Problem{Code: "FORBIDDEN", Message: "当前服务不支持在线管理 OAuth"})
	}
	return &bodyOutput[transport.OAuthSnapshot]{Body: h.opts.OAuthManager.Current()}, nil
}

func (h *Handler) probeOAuth(ctx context.Context, input *oauthTestInput) (*bodyOutput[transport.OAuthProbe], error) {
	if h.opts.OAuthManager == nil {
		return nil, h.toHumaError(ctx, &domain.Problem{Code: "FORBIDDEN", Message: "当前服务不支持在线管理 OAuth"})
	}
	result, err := h.opts.OAuthManager.Probe(ctx, input.Body)
	if err != nil {
		if errors.Is(err, transport.ErrOAuthLimited) {
			return nil, h.toHumaError(ctx, &domain.Problem{Code: "RATE_LIMITED", Message: err.Error()})
		}
		return nil, h.toHumaError(ctx, err)
	}
	return &bodyOutput[transport.OAuthProbe]{Body: result}, nil
}

func (h *Handler) saveOAuth(ctx context.Context, in *oauthSaveInput) (*bodyOutput[transport.OAuthSnapshot], error) {
	cfg := config.OAuthConfig(in.Body.Config)
	return h.applyOAuth(ctx, in.Token, &cfg, in.Body.Revision)
}

func (h *Handler) resetOAuth(ctx context.Context, in *oauthResetInput) (*bodyOutput[transport.OAuthSnapshot], error) {
	return h.applyOAuth(ctx, in.Token, nil, in.Revision)
}

func (h *Handler) applyOAuth(ctx context.Context, token string, cfg *config.OAuthConfig, rev int64) (*bodyOutput[transport.OAuthSnapshot], error) {
	ai := authFromContext(ctx)
	if h.opts.OAuthManager == nil || h.opts.StaticToken == "" {
		return nil, h.toHumaError(ctx, &domain.Problem{Code: "FORBIDDEN", Message: "当前服务不支持在线管理 OAuth"})
	}
	if !h.loginLimiter.allow(ai.IP, h.now()) {
		return nil, h.toHumaError(ctx, &domain.Problem{Code: "RATE_LIMITED", Message: "密钥验证过于频繁，请稍后再试"})
	}
	event := webstate.AuthEvent{IP: ai.IP, UserAgent: ai.UserAgent, SessionID: ai.Session.ID}
	if subtle.ConstantTimeCompare([]byte(token), []byte(h.opts.StaticToken)) != 1 {
		event.Event = "login_fail"
		event.Detail = "OAuth admin verification failed"
		h.recordAuthEvent(ctx, event, h.now())
		return nil, h.toHumaError(ctx, &domain.Problem{Code: "FORBIDDEN", Message: "管理员访问密钥不正确"})
	}
	s, err := h.opts.OAuthManager.Apply(ctx, cfg, rev)
	if err != nil {
		switch {
		case errors.Is(err, webstate.ErrOAuthConflict):
			return nil, h.toHumaError(ctx, &domain.Problem{Code: "CONFLICT", Message: err.Error()})
		case errors.Is(err, transport.ErrOAuthSave):
			return nil, h.toHumaError(ctx, err)
		case errors.Is(err, transport.ErrOAuthLimited):
			return nil, h.toHumaError(ctx, &domain.Problem{Code: "RATE_LIMITED", Message: err.Error()})
		default:
			return nil, h.toHumaError(ctx, &domain.Problem{Code: "INVALID_INPUT", Message: err.Error()})
		}
	}
	event.Event = "settings_updated"
	event.Detail = "OAuth source=" + s.Source + " state=" + s.Status.State
	h.recordAuthEvent(ctx, event, h.now())
	return &bodyOutput[transport.OAuthSnapshot]{Body: s}, nil
}
