package transport

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/MicahParks/jwkset"
	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/time/rate"

	"learningwiki/internal/config"
)

const oauthClockSkew = 30 * time.Second

// 只允许非对称签名算法，拒绝 none 与对称算法混淆。
var allowedJWTMethods = []string{
	"RS256", "RS384", "RS512",
	"PS256", "PS384", "PS512",
	"ES256", "ES384", "ES512",
	"EdDSA",
}

// HTTPOptions 定义 HTTP MCP 入口的鉴权、对外规范地址和可选 Web 入口配置。
type HTTPOptions struct {
	StaticToken string
	PublicURL   string
	OAuth       config.OAuthConfig
	// HTTPClient 仅用于授权服务器元数据发现与 JWKS 拉取，留空时使用默认超时客户端。
	HTTPClient *http.Client
	// WebHandler 非空时挂载在根路径，与 /mcp 及 /.well-known/* 共用同一端口。
	WebHandler http.Handler
	// ReadyCheck 非空时由 GET /readyz 调用；返回非 nil 错误时响应 503，不暴露错误详情。
	ReadyCheck func(context.Context) error
	// TrustedProxies 声明受信任反代白名单，仅命中时才读取转发 IP 与 X-Request-Id。
	TrustedProxies []netip.Prefix
	// Logger 为空时默认写入 stderr（JSON，INFO 级别）。
	Logger *slog.Logger
}

type jwtVerifier struct {
	issuer          string
	resource        string
	allowedSubjects map[string]struct{}
	keys            *signingKeys
	kf              keyfunc.Keyfunc
	logger          *slog.Logger
}

func newJWTVerifier(ctx context.Context, publicURL string, oauthCfg config.OAuthConfig, client *http.Client, logger *slog.Logger, probe *OAuthProbe) (*jwtVerifier, error) {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	start := time.Now()
	jwksURL := oauthCfg.JWKSURL
	if jwksURL == "" {
		meta, err := auth.GetAuthServerMetadata(ctx, oauthCfg.Issuer, client)
		if err != nil || meta == nil || meta.Issuer != oauthCfg.Issuer || validateJWKSURL(meta.JWKSURI) != nil {
			msg := "无法发现公钥地址，请检查 Issuer 与授权服务器元数据"
			probe.step("discovery", "failed", msg, start)
			return nil, errors.New(msg)
		}
		jwksURL = meta.JWKSURI
		probe.step("discovery", "passed", "元数据与 Issuer 一致", start)
	} else {
		probe.step("discovery", "skipped", "使用指定的公钥地址", start)
	}
	probe.Resolved = jwksURL
	start = time.Now()
	keys := &signingKeys{Storage: jwkset.NewMemoryStorage(), status: OAuthStatus{State: "unavailable", Resolved: jwksURL}}
	store, err := jwkset.NewStorageFromHTTP(jwksURL, jwkset.HTTPClientStorageOptions{
		Client: client, Ctx: ctx, Storage: keys, HTTPTimeout: 10 * time.Second,
		RefreshInterval: time.Hour, RefreshErrorHandler: keys.failed,
	})
	if err != nil && !errors.Is(err, errNoSigningKeys) {
		msg := "无法获取或解析 JWKS，请检查公钥地址与网络连接"
		probe.step("jwks", "failed", msg, start)
		return nil, errors.New(msg)
	}
	probe.step("jwks", "passed", "", start)
	if err != nil {
		probe.step("keys", "failed", errNoSigningKeys.Error(), time.Now())
		return nil, errNoSigningKeys
	}
	probe.KeyCount = keys.snapshot().KeyCount
	probe.step("keys", "passed", "", time.Now())
	storage, err := jwkset.NewHTTPClient(jwkset.HTTPClientOptions{
		HTTPURLs:          map[string]jwkset.Storage{jwksURL: store},
		RefreshUnknownKID: rate.NewLimiter(rate.Every(5*time.Second), 2),
		RateLimitWaitMax:  time.Second,
	})
	if err != nil {
		return nil, err
	}
	kf, err := keyfunc.New(keyfunc.Options{Ctx: ctx, Storage: storage})
	if err != nil {
		return nil, err
	}
	subjects := make(map[string]struct{}, len(oauthCfg.AllowedSubjects))
	for _, sub := range oauthCfg.AllowedSubjects {
		subjects[sub] = struct{}{}
	}
	return &jwtVerifier{
		issuer:          oauthCfg.Issuer,
		resource:        publicURL,
		allowedSubjects: subjects,
		kf:              kf,
		keys:            keys,
		logger:          logger,
	}, nil
}

func (v *jwtVerifier) Verify(ctx context.Context, raw string) (*auth.TokenInfo, error) {
	if strings.Count(raw, ".") != 2 {
		v.recordReject(ctx, "malformed_jwt", nil)
		return nil, auth.ErrInvalidToken
	}
	claims := jwt.MapClaims{}
	token, err := jwt.ParseWithClaims(raw, claims, v.kf.KeyfuncCtx(ctx),
		jwt.WithValidMethods(allowedJWTMethods),
		jwt.WithIssuer(v.issuer),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(oauthClockSkew),
	)
	if err != nil || !token.Valid {
		reason := "jwt_parse_failed"
		if errors.Is(err, jwt.ErrTokenExpired) {
			reason = "jwt_expired"
		}
		v.recordReject(ctx, reason, err)
		return nil, auth.ErrInvalidToken
	}
	aud, err := claims.GetAudience()
	if err != nil || !oauthex.MatchesResource(aud, v.resource) {
		v.recordReject(ctx, "audience_mismatch", err)
		return nil, auth.ErrInvalidToken
	}
	sub, err := claims.GetSubject()
	if err != nil {
		v.recordReject(ctx, "missing_subject", err)
		return nil, auth.ErrInvalidToken
	}
	if _, ok := v.allowedSubjects[sub]; !ok {
		v.recordReject(ctx, "subject_not_allowed", nil)
		return nil, auth.ErrInvalidToken
	}
	exp, err := claims.GetExpirationTime()
	if err != nil || exp == nil {
		v.recordReject(ctx, "missing_expiration", err)
		return nil, auth.ErrInvalidToken
	}
	setMCPAuthMethod(ctx, "oauth_jwt")
	return &auth.TokenInfo{
		UserID:     sub,
		Scopes:     extractScopes(claims),
		Expiration: exp.Time,
	}, nil
}

func (v *jwtVerifier) recordReject(ctx context.Context, reason string, err error) {
	setMCPRejectReason(ctx, reason)
	if v.logger != nil && v.logger.Enabled(ctx, slog.LevelDebug) {
		// 仅记录失败分类与校验错误原因，绝不打印原始 JWT。
		attrs := []slog.Attr{slog.String("reason", reason)}
		if err != nil {
			attrs = append(attrs, slog.String("error", err.Error()))
		}
		v.logger.LogAttrs(ctx, slog.LevelDebug, "oauth jwt rejected", attrs...)
	}
}

func newDualVerifier(staticToken string, requiredScopes []string, jwtv *jwtVerifier) auth.TokenVerifier {
	scopesCopy := slices.Clone(requiredScopes)
	return func(ctx context.Context, raw string, _ *http.Request) (*auth.TokenInfo, error) {
		if staticToken != "" && subtle.ConstantTimeCompare([]byte(raw), []byte(staticToken)) == 1 {
			setMCPAuthMethod(ctx, "static_token")
			// RequireBearerToken 要求 TokenInfo 携带过期时间；此处仅给已通过静态校验的本地/远程 CLI 凭据短窗口，
			// 不开启全局 AllowMissingExpiration，以免放宽对 OAuth JWT exp 的强制校验。
			return &auth.TokenInfo{
				UserID:     "static-token",
				Scopes:     scopesCopy,
				Expiration: time.Now().Add(time.Minute),
			}, nil
		}
		if jwtv == nil {
			setMCPRejectReason(ctx, "invalid_static_token")
			return nil, auth.ErrInvalidToken
		}
		return jwtv.Verify(ctx, raw)
	}
}

func extractScopes(claims jwt.MapClaims) []string {
	var out []string
	add := func(s string) {
		for _, part := range strings.Fields(s) {
			if !slices.Contains(out, part) {
				out = append(out, part)
			}
		}
	}
	if v, ok := claims["scope"].(string); ok {
		add(v)
	}
	switch v := claims["scp"].(type) {
	case string:
		add(v)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				add(s)
			}
		}
	}
	return out
}

func protectedResourceMetadataInfo(publicURL string) (metadataURL, metadataPath, publicOrigin string, err error) {
	u, err := url.Parse(publicURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", "", "", errors.New("server.public_url 无效")
	}
	publicOrigin = u.Scheme + "://" + u.Host
	trimmedPath := strings.TrimSuffix(u.Path, "/")
	metadataPath = "/.well-known/oauth-protected-resource" + trimmedPath
	metadataURL = publicOrigin + metadataPath
	return metadataURL, metadataPath, publicOrigin, nil
}

func validateJWKSURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return errors.New("URL 格式非法")
	}
	host := u.Hostname()
	isLoopback := host == "localhost" || net.ParseIP(host).IsLoopback()
	if u.Scheme == "https" || u.Scheme == "http" && isLoopback {
		return nil
	}
	return errors.New("必须使用 HTTPS（仅回环允许 HTTP）")
}
