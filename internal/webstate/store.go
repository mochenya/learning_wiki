// Package webstate 维护独立于学习库的 Web 运行态 SQLite（会话、动态设置与审计日志）。
package webstate

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"learningwiki/internal/domain"
	_ "modernc.org/sqlite"
)

//go:embed 001.sql
var initialSQL string

//go:embed 002.sql
var migration002SQL string

const (
	// LocalTokenFingerprint 标识仅限本机回环一次性启动码签发的会话指纹。
	LocalTokenFingerprint = "local"

	maxAuthEvents = 2000
	maxAccessLogs = 10000
	pruneEvery    = 64
)

// Store 管理独立的 web.db 连接池。
type Store struct {
	db          *sql.DB
	accessCount atomic.Uint64
	eventCount  atomic.Uint64
}

// Settings 描述可由 Web 后台热修改的站点与应用设置。
type Settings struct {
	AllowAnonymous         bool   `json:"allow_anonymous" doc:"是否开启匿名只读访问（默认 false）"`
	HideSourceLocator      bool   `json:"hide_source_locator" doc:"匿名只读时是否隐藏 source.url 与 source.session_id（默认 true）"`
	RobotsDisallow         bool   `json:"robots_disallow" doc:"/robots.txt 是否禁止搜索引擎抓取（默认 true）"`
	SessionTTLDays         int    `json:"session_ttl_days" doc:"管理员登录会话与 Cookie 有效天数（1~90，默认 14）"`
	SiteTitle              string `json:"site_title" doc:"站点展示标题"`
	SiteSubtitle           string `json:"site_subtitle" doc:"站点副标题或简介"`
	AccessLogEnabled       bool   `json:"access_log_enabled" doc:"是否将 API 浏览请求写入 web_access_logs"`
	AccessLogRetentionDays int    `json:"access_log_retention_days" doc:"访问日志保留天数（1~365，默认 30）"`
}

// SettingsPatch 表示 PATCH /api/v1/web/settings 的局部更新输入。
type SettingsPatch struct {
	AllowAnonymous         *bool   `json:"allow_anonymous,omitempty" doc:"开关匿名只读访问"`
	HideSourceLocator      *bool   `json:"hide_source_locator,omitempty" doc:"开关匿名来源定位符脱敏"`
	RobotsDisallow         *bool   `json:"robots_disallow,omitempty" doc:"开关搜索引擎禁止抓取"`
	SessionTTLDays         *int    `json:"session_ttl_days,omitempty" minimum:"1" maximum:"90" doc:"登录有效天数（1~90）"`
	SiteTitle              *string `json:"site_title,omitempty" minLength:"1" maxLength:"80" doc:"站点标题（1~80 字符）"`
	SiteSubtitle           *string `json:"site_subtitle,omitempty" maxLength:"200" doc:"站点副标题（最多 200 字符）"`
	AccessLogEnabled       *bool   `json:"access_log_enabled,omitempty" doc:"开关 API 访问日志记录"`
	AccessLogRetentionDays *int    `json:"access_log_retention_days,omitempty" minimum:"1" maximum:"365" doc:"访问日志保留天数（1~365）"`
}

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

// AuthEvent 表示登录、退出、踢设备与设置变更等安全审计事件。
type AuthEvent struct {
	ID        int64  `json:"id" doc:"自增事件序号"`
	Event     string `json:"event" enum:"login_ok,login_fail,logout,kick,settings_updated" doc:"事件类型：login_ok、login_fail、logout、kick 或 settings_updated"`
	IP        string `json:"ip" doc:"触发事件的客户端真实 IP"`
	UserAgent string `json:"user_agent" doc:"请求 User-Agent（截断至 256 字符）"`
	SessionID string `json:"session_id,omitempty" doc:"关联的 Web 会话 ID"`
	Detail    string `json:"detail,omitempty" doc:"非敏感的变更摘要（不含任何凭据）"`
	CreatedAt string `json:"created_at" format:"date-time" doc:"事件时间（RFC3339）"`
}

// AccessLog 表示一条有意义的 Web API 访问记录。
type AccessLog struct {
	ID        int64  `json:"id" doc:"自增访问日志序号"`
	IP        string `json:"ip" doc:"客户端真实 IP"`
	Actor     string `json:"actor" enum:"anonymous,admin" doc:"请求身份：anonymous 或 admin"`
	SessionID string `json:"session_id,omitempty" doc:"管理员请求时关联的会话 ID"`
	Method    string `json:"method" doc:"HTTP 方法"`
	Path      string `json:"path" doc:"访问的 API 路径"`
	Status    int    `json:"status" doc:"HTTP 响应状态码"`
	UserAgent string `json:"user_agent" doc:"请求 User-Agent"`
	CreatedAt string `json:"created_at" format:"date-time" doc:"访问时间（RFC3339）"`
}

// Page 与主 API 保持一致的游标分页包装。
type Page[T any] struct {
	Items      []T    `json:"items" doc:"当前页日志条目"`
	NextCursor string `json:"next_cursor,omitempty" doc:"下一页不透明游标，末页时省略"`
}

// LogQuery 描述日志分页与过滤参数。
type LogQuery struct {
	Actor  string
	IP     string
	Event  string
	Limit  int
	Cursor string
}

// DefaultSettings 返回安全优先的默认 Web 站点设置。
func DefaultSettings() Settings {
	return Settings{
		AllowAnonymous:         false,
		HideSourceLocator:      true,
		RobotsDisallow:         true,
		SessionTTLDays:         14,
		SiteTitle:              "Learning Wiki",
		SiteSubtitle:           "",
		AccessLogEnabled:       true,
		AccessLogRetentionDays: 30,
	}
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

// Open 打开或自动初始化独立的 web.db，权限限制为 0600 并启用 WAL。
func Open(ctx context.Context, path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uriPath := filepath.ToSlash(abs)
	if volume := filepath.VolumeName(abs); volume != "" {
		if len(volume) != 2 || volume[1] != ':' {
			return nil, errors.New("Web 状态库需要本地盘符路径，不支持 UNC 或设备路径")
		}
		uriPath = "/" + uriPath
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(abs, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		if closeErr := f.Close(); closeErr != nil {
			return nil, closeErr
		}
	} else if !errors.Is(err, os.ErrExist) {
		return nil, err
	}

	uri := url.URL{Scheme: "file", Path: uriPath}
	db, err := sql.Open("sqlite", uri.String()+"?mode=rw&_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	// 单进程单连接上限可避免 modernc sqlite 在高并发写日志时产生多余锁竞争。
	db.SetMaxOpenConns(4)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		db.Close()
		return nil, err
	}
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		tx.Rollback()
		db.Close()
		return nil, err
	}
	switch version {
	case 2:
		if err := tx.Commit(); err != nil {
			db.Close()
			return nil, err
		}
	case 1:
		if _, err := tx.ExecContext(ctx, migration002SQL); err != nil {
			tx.Rollback()
			db.Close()
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			db.Close()
			return nil, err
		}
	case 0:
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master").Scan(&count); err != nil {
			tx.Rollback()
			db.Close()
			return nil, err
		}
		if count > 0 {
			tx.Rollback()
			db.Close()
			return nil, errors.New("拒绝初始化已有数据的未知 Web 状态库")
		}
		if _, err := tx.ExecContext(ctx, initialSQL); err != nil {
			tx.Rollback()
			db.Close()
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, migration002SQL); err != nil {
			tx.Rollback()
			db.Close()
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			db.Close()
			return nil, err
		}
		if _, err := db.ExecContext(ctx, "PRAGMA journal_mode=WAL"); err != nil {
			db.Close()
			return nil, err
		}
	default:
		tx.Rollback()
		db.Close()
		return nil, fmt.Errorf("Web 状态库版本 %d 不兼容", version)
	}
	return &Store{db: db}, nil
}

// Close 关闭底层数据库连接池。
func (s *Store) Close() error { return s.db.Close() }

// Ping 执行轻量级查询确认 Web 状态库当前可访问，适合高频就绪探针。
func (s *Store) Ping(ctx context.Context) error {
	var ok int
	return s.db.QueryRowContext(ctx, "SELECT 1").Scan(&ok)
}

// GetSettings 读取当前生效的 Web 动态设置，未持久化项回退到默认值。
func (s *Store) GetSettings(ctx context.Context) (Settings, error) {
	out := DefaultSettings()
	rows, err := s.db.QueryContext(ctx, "SELECT key, value FROM web_settings")
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return out, err
		}
		switch key {
		case "allow_anonymous":
			_ = json.Unmarshal([]byte(raw), &out.AllowAnonymous)
		case "hide_source_locator":
			_ = json.Unmarshal([]byte(raw), &out.HideSourceLocator)
		case "robots_disallow":
			_ = json.Unmarshal([]byte(raw), &out.RobotsDisallow)
		case "session_ttl_days":
			_ = json.Unmarshal([]byte(raw), &out.SessionTTLDays)
		case "site_title":
			_ = json.Unmarshal([]byte(raw), &out.SiteTitle)
		case "site_subtitle":
			_ = json.Unmarshal([]byte(raw), &out.SiteSubtitle)
		case "access_log_enabled":
			_ = json.Unmarshal([]byte(raw), &out.AccessLogEnabled)
		case "access_log_retention_days":
			_ = json.Unmarshal([]byte(raw), &out.AccessLogRetentionDays)
		}
	}
	return out, rows.Err()
}

// PatchSettings 校验并局部更新白名单设置，返回最新设置及发生变化的条目说明。
func (s *Store) PatchSettings(ctx context.Context, patch SettingsPatch, now time.Time) (Settings, []string, error) {
	cur, err := s.GetSettings(ctx)
	if err != nil {
		return cur, nil, err
	}
	updates := map[string]any{}
	var changes []string

	if patch.AllowAnonymous != nil {
		if cur.AllowAnonymous != *patch.AllowAnonymous {
			changes = append(changes, fmt.Sprintf("allow_anonymous: %t -> %t", cur.AllowAnonymous, *patch.AllowAnonymous))
		}
		cur.AllowAnonymous = *patch.AllowAnonymous
		updates["allow_anonymous"] = cur.AllowAnonymous
	}
	if patch.HideSourceLocator != nil {
		if cur.HideSourceLocator != *patch.HideSourceLocator {
			changes = append(changes, fmt.Sprintf("hide_source_locator: %t -> %t", cur.HideSourceLocator, *patch.HideSourceLocator))
		}
		cur.HideSourceLocator = *patch.HideSourceLocator
		updates["hide_source_locator"] = cur.HideSourceLocator
	}
	if patch.RobotsDisallow != nil {
		if cur.RobotsDisallow != *patch.RobotsDisallow {
			changes = append(changes, fmt.Sprintf("robots_disallow: %t -> %t", cur.RobotsDisallow, *patch.RobotsDisallow))
		}
		cur.RobotsDisallow = *patch.RobotsDisallow
		updates["robots_disallow"] = cur.RobotsDisallow
	}
	if patch.SessionTTLDays != nil {
		v := *patch.SessionTTLDays
		if v < 1 || v > 90 {
			return cur, nil, domain.Invalid("session_ttl_days", "登录有效期必须在 1 到 90 天之间")
		}
		if cur.SessionTTLDays != v {
			changes = append(changes, fmt.Sprintf("session_ttl_days: %d -> %d", cur.SessionTTLDays, v))
		}
		cur.SessionTTLDays = v
		updates["session_ttl_days"] = v
	}
	if patch.SiteTitle != nil {
		v := strings.TrimSpace(*patch.SiteTitle)
		if v == "" || utf8.RuneCountInString(v) > 80 {
			return cur, nil, domain.Invalid("site_title", "站点标题长度需在 1 到 80 个字符之间")
		}
		if cur.SiteTitle != v {
			changes = append(changes, "site_title updated")
		}
		cur.SiteTitle = v
		updates["site_title"] = v
	}
	if patch.SiteSubtitle != nil {
		v := strings.TrimSpace(*patch.SiteSubtitle)
		if utf8.RuneCountInString(v) > 200 {
			return cur, nil, domain.Invalid("site_subtitle", "站点副标题不能超过 200 个字符")
		}
		if cur.SiteSubtitle != v {
			changes = append(changes, "site_subtitle updated")
		}
		cur.SiteSubtitle = v
		updates["site_subtitle"] = v
	}
	if patch.AccessLogEnabled != nil {
		if cur.AccessLogEnabled != *patch.AccessLogEnabled {
			changes = append(changes, fmt.Sprintf("access_log_enabled: %t -> %t", cur.AccessLogEnabled, *patch.AccessLogEnabled))
		}
		cur.AccessLogEnabled = *patch.AccessLogEnabled
		updates["access_log_enabled"] = cur.AccessLogEnabled
	}
	if patch.AccessLogRetentionDays != nil {
		v := *patch.AccessLogRetentionDays
		if v < 1 || v > 365 {
			return cur, nil, domain.Invalid("access_log_retention_days", "访问日志保留天数必须在 1 到 365 之间")
		}
		if cur.AccessLogRetentionDays != v {
			changes = append(changes, fmt.Sprintf("access_log_retention_days: %d -> %d", cur.AccessLogRetentionDays, v))
		}
		cur.AccessLogRetentionDays = v
		updates["access_log_retention_days"] = v
	}
	if len(updates) == 0 {
		return cur, nil, domain.Invalid("settings", "至少需要提供一个要修改的配置项")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return cur, nil, err
	}
	defer tx.Rollback()
	ts := now.UTC().Unix()
	for k, v := range updates {
		raw, err := json.Marshal(v)
		if err != nil {
			return cur, nil, err
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO web_settings(key, value, updated_at) VALUES(?, ?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at",
			k, string(raw), ts); err != nil {
			return cur, nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return cur, nil, err
	}
	return cur, changes, nil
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

// RecordAuthEvent 写入安全审计事件并按上限滚动清理旧记录。
func (s *Store) RecordAuthEvent(ctx context.Context, ev AuthEvent, now time.Time) error {
	ts := now.UTC().Unix()
	if _, err := s.db.ExecContext(ctx,
		"INSERT INTO auth_events(event, ip, user_agent, session_id, detail, created_at) VALUES(?,?,?,?,?,?)",
		ev.Event, ev.IP, truncateRunes(ev.UserAgent, 256), ev.SessionID, truncateRunes(ev.Detail, 256), ts,
	); err != nil {
		return err
	}
	if s.eventCount.Add(1)%pruneEvery == 0 {
		_, _ = s.db.ExecContext(ctx,
			"DELETE FROM auth_events WHERE id NOT IN (SELECT id FROM auth_events ORDER BY id DESC LIMIT ?)",
			maxAuthEvents,
		)
	}
	return nil
}

// RecordAccessLog 写入访问记录，并定期按保留天数和总条数上限清理历史行。
func (s *Store) RecordAccessLog(ctx context.Context, entry AccessLog, retentionDays int, now time.Time) error {
	ts := now.UTC().Unix()
	if _, err := s.db.ExecContext(ctx,
		"INSERT INTO web_access_logs(ip, actor, session_id, method, path, status, user_agent, created_at) VALUES(?,?,?,?,?,?,?,?)",
		entry.IP, entry.Actor, entry.SessionID, entry.Method, truncateRunes(entry.Path, 256), entry.Status, truncateRunes(entry.UserAgent, 256), ts,
	); err != nil {
		return err
	}
	if s.accessCount.Add(1)%pruneEvery == 0 {
		s.PruneAccessLogs(ctx, retentionDays, now)
	}
	return nil
}

// PruneAccessLogs 清理超过保留天数或超过容量上限的访问记录。
func (s *Store) PruneAccessLogs(ctx context.Context, retentionDays int, now time.Time) {
	if retentionDays > 0 {
		cutoff := now.UTC().Add(-time.Duration(retentionDays) * 24 * time.Hour).Unix()
		_, _ = s.db.ExecContext(ctx, "DELETE FROM web_access_logs WHERE created_at < ?", cutoff)
	}
	_, _ = s.db.ExecContext(ctx,
		"DELETE FROM web_access_logs WHERE id NOT IN (SELECT id FROM web_access_logs ORDER BY id DESC LIMIT ?)",
		maxAccessLogs,
	)
}

// ListAuthEvents 按时间倒序分页读取安全审计事件。
func (s *Store) ListAuthEvents(ctx context.Context, q LogQuery) (Page[AuthEvent], error) {
	limit, beforeID, err := parseLogPagination(q)
	if err != nil {
		return Page[AuthEvent]{}, err
	}
	var where []string
	var args []any
	if beforeID > 0 {
		where = append(where, "id < ?")
		args = append(args, beforeID)
	}
	if q.Event != "" {
		where = append(where, "event = ?")
		args = append(args, q.Event)
	}
	if q.IP != "" {
		where = append(where, "ip = ?")
		args = append(args, q.IP)
	}
	stmt := "SELECT id, event, ip, user_agent, session_id, detail, created_at FROM auth_events"
	if len(where) > 0 {
		stmt += " WHERE " + strings.Join(where, " AND ")
	}
	stmt += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, stmt, args...)
	if err != nil {
		return Page[AuthEvent]{}, err
	}
	defer rows.Close()
	items := []AuthEvent{}
	for rows.Next() {
		var e AuthEvent
		var ts int64
		if err := rows.Scan(&e.ID, &e.Event, &e.IP, &e.UserAgent, &e.SessionID, &e.Detail, &ts); err != nil {
			return Page[AuthEvent]{}, err
		}
		e.CreatedAt = formatUnix(ts)
		items = append(items, e)
	}
	if err := rows.Err(); err != nil {
		return Page[AuthEvent]{}, err
	}
	out := Page[AuthEvent]{Items: items}
	if len(items) > limit {
		out.Items = items[:limit]
		out.NextCursor = encodeIDCursor(out.Items[limit-1].ID)
	}
	return out, nil
}

// ListAccessLogs 按时间倒序分页读取访问日志。
func (s *Store) ListAccessLogs(ctx context.Context, q LogQuery) (Page[AccessLog], error) {
	limit, beforeID, err := parseLogPagination(q)
	if err != nil {
		return Page[AccessLog]{}, err
	}
	if q.Actor != "" && q.Actor != "anonymous" && q.Actor != "admin" {
		return Page[AccessLog]{}, domain.Invalid("actor", "actor 仅支持 anonymous 或 admin")
	}
	var where []string
	var args []any
	if beforeID > 0 {
		where = append(where, "id < ?")
		args = append(args, beforeID)
	}
	if q.Actor != "" {
		where = append(where, "actor = ?")
		args = append(args, q.Actor)
	}
	if q.IP != "" {
		where = append(where, "ip = ?")
		args = append(args, q.IP)
	}
	stmt := "SELECT id, ip, actor, session_id, method, path, status, user_agent, created_at FROM web_access_logs"
	if len(where) > 0 {
		stmt += " WHERE " + strings.Join(where, " AND ")
	}
	stmt += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, stmt, args...)
	if err != nil {
		return Page[AccessLog]{}, err
	}
	defer rows.Close()
	items := []AccessLog{}
	for rows.Next() {
		var l AccessLog
		var ts int64
		if err := rows.Scan(&l.ID, &l.IP, &l.Actor, &l.SessionID, &l.Method, &l.Path, &l.Status, &l.UserAgent, &ts); err != nil {
			return Page[AccessLog]{}, err
		}
		l.CreatedAt = formatUnix(ts)
		items = append(items, l)
	}
	if err := rows.Err(); err != nil {
		return Page[AccessLog]{}, err
	}
	out := Page[AccessLog]{Items: items}
	if len(items) > limit {
		out.Items = items[:limit]
		out.NextCursor = encodeIDCursor(out.Items[limit-1].ID)
	}
	return out, nil
}

func parseLogPagination(q LogQuery) (limit int, beforeID int64, err error) {
	limit = q.Limit
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 100 {
		return 0, 0, domain.Invalid("limit", "limit 必须在 1 到 100 之间")
	}
	if q.Cursor != "" {
		b, err := base64.RawURLEncoding.DecodeString(q.Cursor)
		if err != nil {
			return 0, 0, domain.Invalid("cursor", "请沿用上一页的 next_cursor")
		}
		id, err := strconv.ParseInt(string(b), 10, 64)
		if err != nil || id <= 0 {
			return 0, 0, domain.Invalid("cursor", "请沿用上一页的 next_cursor")
		}
		beforeID = id
	}
	return limit, beforeID, nil
}

func encodeIDCursor(id int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(id, 10)))
}

func formatUnix(sec int64) string {
	return time.Unix(sec, 0).UTC().Format(time.RFC3339)
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max])
}
