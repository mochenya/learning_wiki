package sqlite

import (
	"errors"
	"path/filepath"
	"testing"

	"learningwiki/internal/domain"
	"learningwiki/internal/webstate"
)

func TestRejectWrongDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wiki.db")
	db, err := Open(t.Context(), path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if wrong, err := webstate.Open(t.Context(), path); err == nil {
		_ = wrong.Close()
		t.Fatal("Web 迁移不能作用于学习库")
	}
	if err := db.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestSearchFailureRollsBackSession(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "wiki.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var indexErr error
	err = db.Transact(ctx, false, false, func(tx *Tx) error {
		for _, c := range []domain.Concept{{ID: "cs"}, {ID: "tree", Parents: []string{"cs"}}} {
			if err := tx.SaveConcept(ctx, c); err != nil {
				return err
			}
		}
		// 在同一临时库事务内移除 FTS 表，让 SaveSession 最后一步失败。回滚也应恢复原表。
		if _, err := tx.tx.ExecContext(ctx, "DROP TABLE search"); err != nil {
			return err
		}
		indexErr = tx.SaveSession(ctx, domain.Session{ID: "s1", Title: "树", Links: []domain.Link{{ID: "tree"}}})
		if indexErr == nil {
			t.Fatal("未触发索引写入失败")
		}
		var count int
		if err := tx.tx.QueryRowContext(ctx, "SELECT count(*) FROM session_concepts").Scan(&count); err != nil || count != 1 {
			t.Fatalf("预期索引前已写入关联，得到 %d, %v", count, err)
		}
		return indexErr
	})
	if indexErr == nil || !errors.Is(err, indexErr) {
		t.Fatalf("未保留索引错误 %v", err)
	}
	for _, table := range schema.Tables {
		var count int
		if err := db.db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != 0 {
			t.Errorf("回滚后 %s 行数 = %d, %v", table, count, err)
		}
	}
}
