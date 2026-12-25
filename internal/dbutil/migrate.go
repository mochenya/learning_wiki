package dbutil

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
)

func version(ctx context.Context, tx *sql.Tx) (int, error) {
	var v int
	err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	return v, err
}

// 两个库的版本号可能相同。旧库没有独立标识，迁移前必须核对各自的标志表。
func (s Schema) checkTables(ctx context.Context, tx *sql.Tx) error {
	for _, name := range s.Tables {
		var found bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name=?)", name).Scan(&found); err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("缺少标志表 %s，请核对数据库路径", name)
		}
	}
	return nil
}

func (s Schema) migrate(ctx context.Context, db *sql.DB, upgrade bool) error {
	files, err := fs.Glob(s.Migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	if len(files) == 0 || len(s.Tables) == 0 {
		return errors.New("未配置迁移或标志表")
	}
	for i, file := range files {
		if file != fmt.Sprintf("migrations/%03d.sql", i+1) {
			return fmt.Errorf("迁移编号应从 001 开始且连续，发现 %s", file)
		}
	}

	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: !upgrade})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	v, err := version(ctx, tx)
	if err != nil {
		return err
	}
	if v < 0 || v > len(files) {
		return fmt.Errorf("数据库版本 %d 不兼容，程序最高支持 %d", v, len(files))
	}
	if v == 0 {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema").Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return errors.New("拒绝初始化已有数据的未知库")
		}
	} else if err := s.checkTables(ctx, tx); err != nil {
		return err
	}
	if v == len(files) {
		return tx.Commit()
	}
	if !upgrade {
		return fmt.Errorf("数据库版本 %d 需要升级到 %d，请先备份并运行 learningwiki init", v, len(files))
	}
	// 一次启动涉及的所有迁移共用事务，中途失败时连同 user_version 一起回滚。
	for i := v; i < len(files); i++ {
		data, err := fs.ReadFile(s.Migrations, files[i])
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, string(data)); err != nil {
			return fmt.Errorf("执行 %s: %w", files[i], err)
		}
		if got, err := version(ctx, tx); err != nil {
			return err
		} else if got != i+1 {
			return fmt.Errorf("%s 结束后 user_version 为 %d，应为 %d", files[i], got, i+1)
		}
	}
	if err := s.checkTables(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}
