package webstate

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"learningwiki/internal/domain"
)

// WebSession 描述一条已登录 Web 设备会话。
type WebSession struct {
	ID         string `json:"id" doc:"对外展示的设备会话短 ID（ws_ 前缀），用于改备注或踢下线操作"`
	TokenFP    string `json:"-"`
	DeviceName string `json:"device_name" doc:"设备显示名或自定义备注（登录留空时由 User-Agent 自动推导，可随时修改）"`
	UserAgent  string `json:"user_agent" doc:"登录时记录的原始 User-Agent（只读，用于核对真实客户端身份，不被自定义备注覆盖）"`
	CreatedIP  string `json:"created_ip" doc:"首次登录时的客户端真实 IP"`
	LastIP     string `json:"last_ip" doc:"最近一次活跃请求的客户端真实 IP"`
	CreatedAt  string `json:"created_at" format:"date-time" doc:"会话创建时间（RFC3339）"`
	LastSeenAt string `json:"last_seen_at" format:"date-time" doc:"最近活跃时间（5 分钟节流更新，IP 变更立即更新）"`
	ExpiresAt  string `json:"expires_at" format:"date-time" doc:"服务端权威过期时间（RFC3339）"`
	Current    bool   `json:"current,omitempty" doc:"为 true 表示当前请求所使用的设备会话"`

	LastSeenUnix int64 `json:"-"`
	ExpiresUnix  int64 `json:"-"`
}

// CreateSessionInput 描述新建 Web 会话所需的设备与有效期信息。
type CreateSessionInput struct {
	TokenFP    string
	DeviceName string
	UserAgent  string
	IP         string
	TTL        time.Duration
}

// TokenFingerprint 计算静态主密钥的不可逆短指纹，用于主密钥轮换时自动失效旧会话。
func TokenFingerprint(masterToken string) string {
	if masterToken == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("lw-master-fp:" + masterToken))
	return "tok_" + hex.EncodeToString(sum[:8])
}

// HashSessionToken 计算浏览器会话 Cookie 原文的 SHA-256 十六进制摘要。
func HashSessionToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newSessionSecret() (rawToken, tokenHash, id string, err error) {
	var rawBuf [32]byte
	if _, err = rand.Read(rawBuf[:]); err != nil {
		return "", "", "", err
	}
	var idBuf [8]byte
	if _, err = rand.Read(idBuf[:]); err != nil {
		return "", "", "", err
	}
	rawToken = base64.RawURLEncoding.EncodeToString(rawBuf[:])
	tokenHash = HashSessionToken(rawToken)
	id = "ws_" + hex.EncodeToString(idBuf[:])
	return rawToken, tokenHash, id, nil
}

// CreateSession 创建一条新的有状态 Web 会话，返回仅此一次可见的 Cookie 原文与会话元信息。
func (s *Store) CreateSession(ctx context.Context, in CreateSessionInput, now time.Time) (string, WebSession, error) {
	if in.TTL <= 0 {
		in.TTL = 14 * 24 * time.Hour
	}
	in.DeviceName = truncateRunes(strings.TrimSpace(in.DeviceName), 64)
	if in.DeviceName == "" {
		in.DeviceName = "Unknown Device"
	}
	in.UserAgent = truncateRunes(strings.TrimSpace(in.UserAgent), 256)
	rawToken, tokenHash, id, err := newSessionSecret()
	if err != nil {
		return "", WebSession{}, err
	}
	nowUTC := now.UTC()
	nowUnix := nowUTC.Unix()
	expUnix := nowUTC.Add(in.TTL).Unix()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", WebSession{}, err
	}
	defer tx.Rollback()
	_, _ = tx.ExecContext(ctx, "DELETE FROM web_sessions WHERE expires_at <= ?", nowUnix)
	_, err = tx.ExecContext(ctx,
		"INSERT INTO web_sessions(id, token_hash, token_fp, device_name, user_agent, created_ip, last_ip, created_at, last_seen_at, expires_at) VALUES(?,?,?,?,?,?,?,?,?,?)",
		id, tokenHash, in.TokenFP, in.DeviceName, in.UserAgent, in.IP, in.IP, nowUnix, nowUnix, expUnix,
	)
	if err != nil {
		return "", WebSession{}, err
	}
	if err := tx.Commit(); err != nil {
		return "", WebSession{}, err
	}
	return rawToken, WebSession{
		ID:           id,
		TokenFP:      in.TokenFP,
		DeviceName:   in.DeviceName,
		UserAgent:    in.UserAgent,
		CreatedIP:    in.IP,
		LastIP:       in.IP,
		CreatedAt:    formatUnix(nowUnix),
		LastSeenAt:   formatUnix(nowUnix),
		ExpiresAt:    formatUnix(expUnix),
		LastSeenUnix: nowUnix,
		ExpiresUnix:  expUnix,
	}, nil
}

// LookupSession 通过 Cookie 原文验证会话是否有效，同时核对允许的主密钥指纹集合。
func (s *Store) LookupSession(ctx context.Context, rawToken string, validFPs []string, now time.Time) (WebSession, bool, error) {
	if rawToken == "" || len(validFPs) == 0 {
		return WebSession{}, false, nil
	}
	hash := HashSessionToken(rawToken)
	nowUnix := now.UTC().Unix()
	var sess WebSession
	var createdUnix, lastSeenUnix, expiresUnix int64
	err := s.db.QueryRowContext(ctx,
		"SELECT id, token_fp, device_name, user_agent, created_ip, last_ip, created_at, last_seen_at, expires_at FROM web_sessions WHERE token_hash = ?",
		hash,
	).Scan(&sess.ID, &sess.TokenFP, &sess.DeviceName, &sess.UserAgent, &sess.CreatedIP, &sess.LastIP, &createdUnix, &lastSeenUnix, &expiresUnix)
	if errors.Is(err, sql.ErrNoRows) {
		return WebSession{}, false, nil
	}
	if err != nil {
		return WebSession{}, false, err
	}
	if expiresUnix <= nowUnix || !slices.Contains(validFPs, sess.TokenFP) {
		_, _ = s.db.ExecContext(ctx, "DELETE FROM web_sessions WHERE id = ?", sess.ID)
		return WebSession{}, false, nil
	}
	sess.CreatedAt = formatUnix(createdUnix)
	sess.LastSeenAt = formatUnix(lastSeenUnix)
	sess.ExpiresAt = formatUnix(expiresUnix)
	sess.LastSeenUnix = lastSeenUnix
	sess.ExpiresUnix = expiresUnix
	return sess, true, nil
}

// TouchSession 节流更新会话最近活跃时间与 IP，避免每个读请求都触发 SQLite 写锁。
func (s *Store) TouchSession(ctx context.Context, sess WebSession, ip string, now time.Time, minInterval time.Duration) error {
	nowUnix := now.UTC().Unix()
	if ip == sess.LastIP && nowUnix-sess.LastSeenUnix < int64(minInterval.Seconds()) {
		return nil
	}
	_, err := s.db.ExecContext(ctx, "UPDATE web_sessions SET last_ip = ?, last_seen_at = ? WHERE id = ?", ip, nowUnix, sess.ID)
	return err
}

// RenameSession 修改指定未过期设备会话的自定义备注名，保留原始 User-Agent 不变。
func (s *Store) RenameSession(ctx context.Context, id, deviceName string, validFPs []string, now time.Time) (WebSession, bool, error) {
	name := strings.TrimSpace(deviceName)
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return WebSession{}, false, domain.Invalid("device_name", "设备备注长度需在 1 到 64 个字符之间")
	}
	nowUnix := now.UTC().Unix()
	var sess WebSession
	var createdUnix, lastSeenUnix, expiresUnix int64
	err := s.db.QueryRowContext(ctx,
		"SELECT id, token_fp, device_name, user_agent, created_ip, last_ip, created_at, last_seen_at, expires_at FROM web_sessions WHERE id = ? AND expires_at > ?",
		id, nowUnix,
	).Scan(&sess.ID, &sess.TokenFP, &sess.DeviceName, &sess.UserAgent, &sess.CreatedIP, &sess.LastIP, &createdUnix, &lastSeenUnix, &expiresUnix)
	if errors.Is(err, sql.ErrNoRows) {
		return WebSession{}, false, nil
	}
	if err != nil {
		return WebSession{}, false, err
	}
	if len(validFPs) > 0 && !slices.Contains(validFPs, sess.TokenFP) {
		return WebSession{}, false, nil
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE web_sessions SET device_name = ? WHERE id = ?", name, id); err != nil {
		return WebSession{}, false, err
	}
	sess.DeviceName = name
	sess.CreatedAt = formatUnix(createdUnix)
	sess.LastSeenAt = formatUnix(lastSeenUnix)
	sess.ExpiresAt = formatUnix(expiresUnix)
	sess.LastSeenUnix = lastSeenUnix
	sess.ExpiresUnix = expiresUnix
	return sess, true, nil
}

// ListSessions 列出所有未过期且符合当前有效指纹集合的登录设备。
func (s *Store) ListSessions(ctx context.Context, currentID string, validFPs []string, now time.Time) ([]WebSession, error) {
	nowUnix := now.UTC().Unix()
	_, _ = s.db.ExecContext(ctx, "DELETE FROM web_sessions WHERE expires_at <= ?", nowUnix)

	rows, err := s.db.QueryContext(ctx,
		"SELECT id, token_fp, device_name, user_agent, created_ip, last_ip, created_at, last_seen_at, expires_at FROM web_sessions WHERE expires_at > ? ORDER BY last_seen_at DESC, created_at DESC",
		nowUnix,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []WebSession{}
	for rows.Next() {
		var sess WebSession
		var createdUnix, lastSeenUnix, expiresUnix int64
		if err := rows.Scan(&sess.ID, &sess.TokenFP, &sess.DeviceName, &sess.UserAgent, &sess.CreatedIP, &sess.LastIP, &createdUnix, &lastSeenUnix, &expiresUnix); err != nil {
			return nil, err
		}
		if len(validFPs) > 0 && !slices.Contains(validFPs, sess.TokenFP) {
			continue
		}
		sess.CreatedAt = formatUnix(createdUnix)
		sess.LastSeenAt = formatUnix(lastSeenUnix)
		sess.ExpiresAt = formatUnix(expiresUnix)
		sess.LastSeenUnix = lastSeenUnix
		sess.ExpiresUnix = expiresUnix
		sess.Current = sess.ID == currentID
		items = append(items, sess)
	}
	return items, rows.Err()
}

// RevokeSession 按对外展示 ID 立即作废单条会话。
func (s *Store) RevokeSession(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, "DELETE FROM web_sessions WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// RevokeOtherSessions 作废除当前会话外的全部设备会话。
func (s *Store) RevokeOtherSessions(ctx context.Context, keepID string) (int64, error) {
	res, err := s.db.ExecContext(ctx, "DELETE FROM web_sessions WHERE id <> ?", keepID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
