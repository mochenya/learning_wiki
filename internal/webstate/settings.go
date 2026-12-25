package webstate

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"learningwiki/internal/domain"
)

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

// GetSettings 读取当前生效的 Web 动态设置，未持久化项回退到默认值。
func (s *Store) GetSettings(ctx context.Context) (Settings, error) {
	return readSettings(ctx, s.db)
}

type settingsReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readSettings(ctx context.Context, reader settingsReader) (Settings, error) {
	out := DefaultSettings()
	rows, err := reader.QueryContext(ctx, "SELECT key, value FROM web_settings")
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return out, err
		}
		var dest any
		switch key {
		case "allow_anonymous":
			dest = &out.AllowAnonymous
		case "hide_source_locator":
			dest = &out.HideSourceLocator
		case "robots_disallow":
			dest = &out.RobotsDisallow
		case "session_ttl_days":
			dest = &out.SessionTTLDays
		case "site_title":
			dest = &out.SiteTitle
		case "site_subtitle":
			dest = &out.SiteSubtitle
		case "access_log_enabled":
			dest = &out.AccessLogEnabled
		case "access_log_retention_days":
			dest = &out.AccessLogRetentionDays
		default:
			continue
		}
		if err := json.Unmarshal([]byte(raw), dest); err != nil {
			return out, fmt.Errorf("读取站点设置 %s: %w", key, err)
		}
	}
	return out, rows.Err()
}

// PatchSettings 校验并局部更新白名单设置，返回最新设置及发生变化的条目说明。
func (s *Store) PatchSettings(ctx context.Context, patch SettingsPatch, now time.Time) (Settings, []string, error) {
	// 先取得写事务，再用同一连接读取旧值，确保返回的设置和审计差异来自同一快照。
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Settings{}, nil, err
	}
	defer tx.Rollback()
	cur, err := readSettings(ctx, tx)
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
