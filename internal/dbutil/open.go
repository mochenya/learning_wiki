// Package dbutil 负责两个本地 SQLite 库的连接、身份检查和版本迁移。
package dbutil

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Schema 声明一个库的迁移目录和从初版起一直存在的标志表。
type Schema struct {
	Name       string
	Migrations fs.FS
	Tables     []string
}

// Create 创建仅当前用户可读写的空文件，目标已存在时拒绝覆盖。
func Create(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	return f.Close()
}

// Open 打开指定类型的库。只有允许升级时才创建文件或执行迁移。
func (s Schema) Open(ctx context.Context, path string, upgrade bool) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uriPath := filepath.ToSlash(abs)
	if volume := filepath.VolumeName(abs); volume != "" {
		if len(volume) != 2 || volume[1] != ':' {
			return nil, errors.New("数据库需要本地盘符路径，不支持 UNC 或设备路径")
		}
		// SQLite 要求盘符位于 URI 路径内，不能将 C: 解析成主机名。
		uriPath = "/" + uriPath
	}
	if upgrade {
		if err := os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
			return nil, err
		}
		if err := Create(abs); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	uri := url.URL{Scheme: "file", Path: uriPath}
	db, err := sql.Open("sqlite", uri.String()+"?mode=rw&_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	if err = s.migrate(ctx, db, upgrade); err == nil && upgrade {
		// SQLite 要求在事务外切换 WAL，必须先确认库身份。
		var mode string
		err = db.QueryRowContext(ctx, "PRAGMA journal_mode=WAL").Scan(&mode)
		if err == nil && mode != "wal" {
			err = fmt.Errorf("无法启用 WAL，当前日志模式为 %s", mode)
		}
	}
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("打开%s失败: %w", s.Name, err)
	}
	return db, nil
}
