package webstate

import (
	"context"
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
	concepts, err := json.Marshal(ev.CreatedConcepts)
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

// ListMCPCalls 按时间倒序分页读取 MCP 工具调用记录。
func (s *Store) ListMCPCalls(ctx context.Context, q LogQuery) (Page[MCPCallLog], error) {
	limit, beforeID, err := parseLogPagination(q)
	if err != nil {
		return Page[MCPCallLog]{}, err
	}
	if q.Status != "" && q.Status != "success" && q.Status != "business_error" && q.Status != "internal_error" {
		return Page[MCPCallLog]{}, domain.Invalid("status", "status 仅支持 success、business_error 或 internal_error")
	}
	var where []string
	var args []any
	if beforeID > 0 {
		where = append(where, "id < ?")
		args = append(args, beforeID)
	}
	if q.Tool != "" {
		where = append(where, "tool = ?")
		args = append(args, q.Tool)
	}
	if q.Status != "" {
		where = append(where, "status = ?")
		args = append(args, q.Status)
	}
	if q.IP != "" {
		where = append(where, "ip = ?")
		args = append(args, q.IP)
	}
	stmt := "SELECT id, tool, transport, client_name, client_version, mcp_session_id, request_id, ip, auth_method, status, problem_code, duration_ms, action, target_id, created_concepts, created_at FROM mcp_tool_calls"
	if len(where) > 0 {
		stmt += " WHERE " + strings.Join(where, " AND ")
	}
	stmt += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit+1)

	rows, err := s.db.QueryContext(ctx, stmt, args...)
	if err != nil {
		return Page[MCPCallLog]{}, err
	}
	defer rows.Close()
	items := []MCPCallLog{}
	for rows.Next() {
		var item MCPCallLog
		var concepts string
		var ts int64
		if err := rows.Scan(&item.ID, &item.Tool, &item.Transport, &item.ClientName, &item.ClientVersion, &item.MCPSessionID, &item.RequestID, &item.IP, &item.AuthMethod, &item.Status, &item.ProblemCode, &item.DurationMS, &item.Action, &item.TargetID, &concepts, &ts); err != nil {
			return Page[MCPCallLog]{}, err
		}
		if err := json.Unmarshal([]byte(concepts), &item.CreatedConcepts); err != nil {
			return Page[MCPCallLog]{}, err
		}
		item.CreatedAt = formatUnix(ts)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return Page[MCPCallLog]{}, err
	}
	out := Page[MCPCallLog]{Items: items}
	if len(items) > limit {
		out.Items = items[:limit]
		out.NextCursor = encodeIDCursor(out.Items[limit-1].ID)
	}
	return out, nil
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
