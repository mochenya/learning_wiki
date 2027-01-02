package transport

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MicahParks/jwkset"
	"github.com/golang-jwt/jwt/v5"

	"learningwiki/internal/config"
	"learningwiki/internal/webstate"
)

func TestOAuthHotSwap(t *testing.T) {
	ctx := t.Context()
	db, err := webstate.Open(ctx, filepath.Join(t.TempDir(), "web.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	idp := newFakeIdP(t)
	const resource = "https://wiki.example.com/mcp"
	opts := HTTPOptions{StaticToken: "static", PublicURL: resource, HTTPClient: idp.server.Client()}
	cfg := config.OAuthConfig{Enabled: true, Issuer: idp.server.URL, AllowedSubjects: []string{"alice"}, RequiredScopes: []string{"wiki"}}
	newManager := func() *OAuthManager {
		m, err := NewOAuthManager(ctx, db, config.OAuthConfig{})
		if err != nil {
			t.Fatal(err)
		}
		if err = m.Start(ctx, newTestMCPServer(t), opts); err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := newManager()
	probe, err := m.Probe(ctx, cfg)
	if err != nil || !probe.OK || len(probe.Checks) != 4 || probe.KeyCount != 1 || m.Current().Config.Enabled {
		t.Fatalf("probe %+v %v", probe, err)
	}
	token := idp.sign(t, idp.key, jwt.MapClaims{"iss": cfg.Issuer, "aud": resource, "sub": "alice", "scope": "wiki", "exp": time.Now().Add(time.Hour).Unix()})
	check := func(enabled bool) {
		t.Helper()
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest("GET", "/.well-known/oauth-protected-resource/mcp", nil))
		if (w.Code == 200 && strings.Contains(w.Body.String(), idp.server.URL)) != enabled {
			t.Fatalf("metadata %d %s", w.Code, w.Body.String())
		}
		for raw, allowed := range map[string]bool{token: enabled, "static": true} {
			req := httptest.NewRequest("POST", "/mcp", strings.NewReader("{}"))
			req.Header.Set("Authorization", "Bearer "+raw)
			w = httptest.NewRecorder()
			m.ServeHTTP(w, req)
			if (w.Code != 401) != allowed {
				t.Fatalf("auth %d %s", w.Code, w.Body.String())
			}
		}
	}
	check(false)
	snapshot, err := m.Apply(ctx, &cfg, 0)
	if err != nil || snapshot.Status.State != "ready" || snapshot.Revision != 1 {
		t.Fatalf("%+v %v", snapshot, err)
	}
	if m.current.snapshot.Status.State != "ready" {
		t.Fatalf("build snapshot status = %+v, want ready", m.current.snapshot.Status)
	}
	check(true)
	broken := cfg
	broken.JWKSURL = idp.server.URL + "/bad"
	if _, err = m.Apply(ctx, &broken, 1); err == nil {
		t.Fatal("accepted missing keys")
	}
	check(true)
	m = newManager()
	check(true)
	if _, err = m.Apply(ctx, nil, 0); !errors.Is(err, webstate.ErrOAuthConflict) {
		t.Fatal(err)
	}
	m.current.keys.failed(ctx, errors.New("offline"))
	if m.Current().Status.State != "degraded" {
		t.Fatal("expected degraded cache")
	}
	check(true)
	if err = m.current.keys.KeyReplaceAll(ctx, nil); !errors.Is(err, errNoSigningKeys) || m.Current().Status.State != "unavailable" {
		t.Fatal("empty set did not revoke keys")
	}
	if _, err = m.Apply(ctx, nil, 1); err != nil {
		t.Fatal(err)
	}
	check(false)
	if s := newManager().Current(); s.Revision != 2 || s.Source != "file" || s.Config.Enabled {
		t.Fatalf("reset %+v", s)
	}
}

func TestOAuthPublicAddresses(t *testing.T) {
	for _, addr := range []string{"0.0.0.1", "127.0.0.1", "::1", "::ffff:10.0.0.1", "169.254.169.254", "100.64.0.1", "192.168.1.1", "fc00::1", "fe80::1", "64:ff9b::7f00:1", "2002:7f00:1::"} {
		if publicOAuthIP(netip.MustParseAddr(addr)) {
			t.Errorf("unexpected public IP %s", addr)
		}
	}
	if !publicOAuthIP(netip.MustParseAddr("1.1.1.1")) {
		t.Fatal("rejected public IP")
	}
	if conn, err := dialOAuth(context.Background(), "tcp", "127.0.0.1:443"); err == nil {
		conn.Close()
		t.Fatal("dialed loopback")
	}
}

func TestSigningKeysReplaceAllPreservesInputSlice(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	encKey, err := jwkset.NewJWKFromKey(&key.PublicKey, jwkset.JWKOptions{
		Metadata: jwkset.JWKMetadataOptions{KID: "enc-key", USE: jwkset.UseEnc},
	})
	if err != nil {
		t.Fatal(err)
	}
	sigKey, err := jwkset.NewJWKFromKey(&key.PublicKey, jwkset.JWKOptions{
		Metadata: jwkset.JWKMetadataOptions{KID: "sig-key", USE: jwkset.UseSig, ALG: jwkset.AlgRS256},
	})
	if err != nil {
		t.Fatal(err)
	}
	input := []jwkset.JWK{encKey, sigKey}
	sk := &signingKeys{Storage: jwkset.NewMemoryStorage()}
	if err := sk.KeyReplaceAll(t.Context(), input); err != nil {
		t.Fatalf("KeyReplaceAll: %v", err)
	}
	if got := sk.snapshot(); got.State != "ready" || got.KeyCount != 1 {
		t.Fatalf("snapshot = %+v, want ready with 1 key", got)
	}
	if input[0].Marshal().KID != "enc-key" || input[1].Marshal().KID != "sig-key" {
		t.Fatalf("input slice mutated: [%q, %q]", input[0].Marshal().KID, input[1].Marshal().KID)
	}
}
