package webstate

import (
	"context"
	"encoding/json"
	"errors"

	"learningwiki/internal/config"
)

// ErrOAuthConflict 表示提交的版本已经过期。
var ErrOAuthConflict = errors.New("OAuth 配置已更新，请刷新页面后重试")

// OAuth 返回整组覆盖与版本。没有覆盖时配置为 nil。
func (s *Store) OAuth(ctx context.Context) (*config.OAuthConfig, int64, error) {
	var raw []byte
	var rev int64
	if err := s.db.QueryRowContext(ctx, "SELECT config_json, revision FROM oauth_settings WHERE id=1").Scan(&raw, &rev); err != nil {
		return nil, 0, err
	}
	if raw == nil {
		return nil, rev, nil
	}
	var cfg config.OAuthConfig
	err := json.Unmarshal(raw, &cfg)
	return &cfg, rev, err
}

// SaveOAuth 按版本原子替换覆盖，nil 表示恢复文件配置。
func (s *Store) SaveOAuth(ctx context.Context, cfg *config.OAuthConfig, rev int64) error {
	var value any
	if cfg != nil {
		b, err := json.Marshal(cfg)
		if err != nil {
			return err
		}
		value = string(b)
	}
	result, err := s.db.ExecContext(ctx, "UPDATE oauth_settings SET config_json=?, revision=revision+1 WHERE id=1 AND revision=?", value, rev)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return ErrOAuthConflict
	}
	return err
}
