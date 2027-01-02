package webstate

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"learningwiki/internal/audit"
	"learningwiki/internal/domain"
)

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

// MCPCallLog 表示一条脱敏的 MCP 工具调用记录。
type MCPCallLog struct {
	ID              int64    `json:"id" doc:"自增调用记录序号"`
	Tool            string   `json:"tool" doc:"调用的 MCP 工具名"`
	Transport       string   `json:"transport" enum:"streamable_http,stdio" doc:"调用传输方式"`
	ClientName      string   `json:"client_name,omitempty" doc:"MCP 客户端名称"`
	ClientVersion   string   `json:"client_version,omitempty" doc:"MCP 客户端版本"`
	MCPSessionID    string   `json:"mcp_session_id,omitempty" doc:"MCP 协议会话 ID"`
	RequestID       string   `json:"request_id,omitempty" doc:"关联的 HTTP 请求 ID"`
	IP              string   `json:"ip,omitempty" doc:"客户端真实 IP（可用时）"`
	AuthMethod      string   `json:"auth_method,omitempty" doc:"鉴权方式"`
	Status          string   `json:"status" enum:"success,business_error,internal_error" doc:"调用结果"`
	ProblemCode     string   `json:"problem_code,omitempty" doc:"业务错误码"`
	DurationMS      int64    `json:"duration_ms" doc:"调用耗时（毫秒）"`
	Action          string   `json:"action,omitempty" enum:"created,updated,unchanged" doc:"写入工具实际动作"`
	TargetID        string   `json:"target_id,omitempty" doc:"写入工具的目标记录 ID"`
	CreatedConcepts []string `json:"created_concepts,omitempty" doc:"联合创建的概念 ID"`
	CreatedAt       string   `json:"created_at" format:"date-time" doc:"调用时间（RFC3339）"`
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
	Tool   string
	Status string
	Limit  int
	Cursor string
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

// RecordMCPCall 写入脱敏的 MCP 工具调用记录，并按总条数上限清理历史行。
func (s *Store) RecordMCPCall(ctx context.Context, ev audit.MCPCall) error {
	now := time.Now().UTC()
	createdConcepts := ev.CreatedConcepts
	if createdConcepts == nil {
		createdConcepts = []string{}
	}
	concepts, err := json.Marshal(createdConcepts)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx,
		"INSERT INTO mcp_tool_calls(tool, transport, client_name, client_version, mcp_session_id, request_id, ip, auth_method, status, problem_code, duration_ms, action, target_id, created_concepts, created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
		ev.Tool, ev.Transport, truncateRunes(ev.ClientName, 128), truncateRunes(ev.ClientVersion, 128), truncateRunes(ev.MCPSessionID, 128), truncateRunes(ev.RequestID, 128), truncateRunes(ev.IP, 128), truncateRunes(ev.AuthMethod, 64), ev.Status, truncateRunes(ev.ProblemCode, 128), ev.DurationMS, ev.Action, truncateRunes(ev.TargetID, 256), string(concepts), now.Unix(),
	); err != nil {
		return err
	}
	if s.mcpCount.Add(1)%pruneEvery == 0 {
		_, _ = s.db.ExecContext(ctx,
			"DELETE FROM mcp_tool_calls WHERE id NOT IN (SELECT id FROM mcp_tool_calls ORDER BY id DESC LIMIT ?)",
			maxMCPCalls,
		)
	}
	return nil
}

type logFilter struct {
	column string
	value  string
}

func listLogPage[T any](
	ctx context.Context,
	db *sql.DB,
	baseSelect string,
	q LogQuery,
	filters []logFilter,
	scan func(*sql.Rows) (T, int64, error),
) (Page[T], error) {
	limit, beforeID, err := parseLogPagination(q)
	if err != nil {
		return Page[T]{}, err
	}
	where := make([]string, 0, len(filters)+1)
	args := make([]any, 0, len(filters)+2)
	if beforeID > 0 {
		where = append(where, "id < ?")
		args = append(args, beforeID)
	}
	for _, f := range filters {
		if f.value != "" {
			where = append(where, f.column+" = ?")
			args = append(args, f.value)
		}
	}
	stmt := baseSelect
	if len(where) > 0 {
		stmt += " WHERE " + strings.Join(where, " AND ")
	}
	stmt += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit+1)

	rows, err := db.QueryContext(ctx, stmt, args...)
	if err != nil {
		return Page[T]{}, err
	}
	defer rows.Close()

	items := []T{}
	var lastID int64
	for rows.Next() {
		item, id, err := scan(rows)
		if err != nil {
			return Page[T]{}, err
		}
		if len(items) < limit {
			lastID = id
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page[T]{}, err
	}
	out := Page[T]{Items: items}
	if len(items) > limit {
		out.Items = items[:limit]
		out.NextCursor = encodeIDCursor(lastID)
	}
	return out, nil
}

// ListMCPCalls 按时间倒序分页读取 MCP 工具调用记录。
func (s *Store) ListMCPCalls(ctx context.Context, q LogQuery) (Page[MCPCallLog], error) {
	if q.Status != "" && q.Status != "success" && q.Status != "business_error" && q.Status != "internal_error" {
		return Page[MCPCallLog]{}, domain.Invalid("status", "status 仅支持 success、business_error 或 internal_error")
	}
	return listLogPage(ctx, s.db,
		"SELECT id, tool, transport, client_name, client_version, mcp_session_id, request_id, ip, auth_method, status, problem_code, duration_ms, action, target_id, created_concepts, created_at FROM mcp_tool_calls",
		q,
		[]logFilter{
			{column: "tool", value: q.Tool},
			{column: "status", value: q.Status},
			{column: "ip", value: q.IP},
		},
		func(rows *sql.Rows) (MCPCallLog, int64, error) {
			var item MCPCallLog
			var concepts string
			var ts int64
			if err := rows.Scan(&item.ID, &item.Tool, &item.Transport, &item.ClientName, &item.ClientVersion, &item.MCPSessionID, &item.RequestID, &item.IP, &item.AuthMethod, &item.Status, &item.ProblemCode, &item.DurationMS, &item.Action, &item.TargetID, &concepts, &ts); err != nil {
				return MCPCallLog{}, 0, err
			}
			if err := json.Unmarshal([]byte(concepts), &item.CreatedConcepts); err != nil {
				return MCPCallLog{}, 0, err
			}
			item.CreatedAt = formatUnix(ts)
			return item, item.ID, nil
		},
	)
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
	return listLogPage(ctx, s.db,
		"SELECT id, event, ip, user_agent, session_id, detail, created_at FROM auth_events",
		q,
		[]logFilter{
			{column: "event", value: q.Event},
			{column: "ip", value: q.IP},
		},
		func(rows *sql.Rows) (AuthEvent, int64, error) {
			var e AuthEvent
			var ts int64
			if err := rows.Scan(&e.ID, &e.Event, &e.IP, &e.UserAgent, &e.SessionID, &e.Detail, &ts); err != nil {
				return AuthEvent{}, 0, err
			}
			e.CreatedAt = formatUnix(ts)
			return e, e.ID, nil
		},
	)
}

// ListAccessLogs 按时间倒序分页读取访问日志。
func (s *Store) ListAccessLogs(ctx context.Context, q LogQuery) (Page[AccessLog], error) {
	if q.Actor != "" && q.Actor != "anonymous" && q.Actor != "admin" {
		return Page[AccessLog]{}, domain.Invalid("actor", "actor 仅支持 anonymous 或 admin")
	}
	return listLogPage(ctx, s.db,
		"SELECT id, ip, actor, session_id, method, path, status, user_agent, created_at FROM web_access_logs",
		q,
		[]logFilter{
			{column: "actor", value: q.Actor},
			{column: "ip", value: q.IP},
		},
		func(rows *sql.Rows) (AccessLog, int64, error) {
			var l AccessLog
			var ts int64
			if err := rows.Scan(&l.ID, &l.IP, &l.Actor, &l.SessionID, &l.Method, &l.Path, &l.Status, &l.UserAgent, &ts); err != nil {
				return AccessLog{}, 0, err
			}
			l.CreatedAt = formatUnix(ts)
			return l, l.ID, nil
		},
	)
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
