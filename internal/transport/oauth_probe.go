package transport

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MicahParks/jwkset"
)

// OAuthCheck 表示一次连接测试中的独立步骤。
type OAuthCheck struct {
	Name       string `json:"name" enum:"config,discovery,jwks,keys"`
	Status     string `json:"status" enum:"passed,failed,skipped"`
	Message    string `json:"message,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

// OAuthProbe 只返回诊断摘要，不透传远端响应或网络错误。
type OAuthProbe struct {
	OK         bool         `json:"ok"`
	Checks     []OAuthCheck `json:"checks"`
	Resolved   string       `json:"resolved_jwks_url,omitempty"`
	KeyCount   int          `json:"key_count"`
	DurationMS int64        `json:"duration_ms"`
}

func (p *OAuthProbe) step(name, status, message string, start time.Time) {
	p.Checks = append(p.Checks, OAuthCheck{name, status, message, time.Since(start).Milliseconds()})
}

// OAuthStatus 描述当前实际用于验签的公钥缓存。
type OAuthStatus struct {
	State       string `json:"state" enum:"disabled,ready,degraded,unavailable"`
	KeyCount    int    `json:"key_count"`
	LastRefresh string `json:"last_refresh_at,omitempty" format:"date-time"`
	Resolved    string `json:"resolved_jwks_url,omitempty"`
}

type signingKeys struct {
	jwkset.Storage
	mu     sync.Mutex
	status OAuthStatus
}

func (s *signingKeys) snapshot() OAuthStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *signingKeys) failed(context.Context, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status.KeyCount > 0 {
		s.status.State = "degraded"
	}
}

var errNoSigningKeys = errors.New("未找到支持的签名公钥")

func usableKey(key jwkset.JWK) bool {
	m := key.Marshal()
	if m.USE != "" && m.USE != "sig" || len(m.KEYOPS) > 0 && !slices.Contains(m.KEYOPS, "verify") {
		return false
	}
	alg := string(m.ALG)
	if alg != "" && !slices.Contains(allowedJWTMethods, alg) {
		return false
	}
	switch key.Key().(type) {
	case *rsa.PublicKey:
		return alg == "" || strings.HasPrefix(alg, "RS") || strings.HasPrefix(alg, "PS")
	case *ecdsa.PublicKey:
		return alg == "" || strings.HasPrefix(alg, "ES")
	case ed25519.PublicKey:
		return alg == "" || alg == "EdDSA"
	}
	return false
}

// KeyReplaceAll 在首次加载和每次轮换时记录真正进入缓存的公钥。
// 空集合可能意味着撤销全部密钥，必须同步清空旧缓存。
func (s *signingKeys) KeyReplaceAll(ctx context.Context, keys []jwkset.JWK) error {
	filtered := make([]jwkset.JWK, 0, len(keys))
	for _, k := range keys {
		if usableKey(k) {
			filtered = append(filtered, k)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.Storage.KeyReplaceAll(ctx, filtered); err != nil {
		return err
	}
	s.status.KeyCount = len(filtered)
	s.status.LastRefresh = time.Now().UTC().Format(time.RFC3339)
	s.status.State = "ready"
	if len(filtered) == 0 {
		s.status.State = "unavailable"
		return errNoSigningKeys
	}
	return nil
}
