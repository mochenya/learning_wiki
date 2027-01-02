// Package webstate 维护独立于学习库的 Web 运行态 SQLite（会话、动态设置、OAuth 动态覆盖、审计日志与 MCP 工具调用日志）。
package webstate

import (
	"context"
	"database/sql"
	"embed"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"learningwiki/internal/dbutil"
)

//go:embed migrations/*.sql
var migrations embed.FS

var schema = dbutil.Schema{
	Name: "Web 状态库", Migrations: migrations,
	Tables: []string{"web_sessions", "web_settings", "auth_events", "web_access_logs"},
}

const (
	// LocalTokenFingerprint 标识仅限本机回环一次性启动码签发的会话指纹。
	LocalTokenFingerprint = "local"

	maxAuthEvents = 2000
	maxAccessLogs = 10000
	maxMCPCalls   = 10000
	pruneEvery    = 64
)

// Store 管理独立的 web.db 连接池。
type Store struct {
	db          *sql.DB
	accessCount atomic.Uint64
	eventCount  atomic.Uint64
	mcpCount    atomic.Uint64
}

// Open 打开独立的 web.db，按需初始化或升级 Web 运行态。
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := schema.Open(ctx, path, true)
	if err != nil {
		return nil, err
	}
	// 限制同一进程写入访问日志时的锁竞争。
	db.SetMaxOpenConns(4)
	return &Store{db: db}, nil
}

// Close 关闭底层数据库连接池。
func (s *Store) Close() error { return s.db.Close() }

// Ping 执行轻量级查询确认 Web 状态库当前可访问，适合高频就绪探针。
func (s *Store) Ping(ctx context.Context) error {
	var ok int
	return s.db.QueryRowContext(ctx, "SELECT 1").Scan(&ok)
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
