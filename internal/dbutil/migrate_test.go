package dbutil

import (
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestMigrationSequence(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "历史 #1.db")
	files := fstest.MapFS{
		"migrations/001.sql": {Data: []byte("CREATE TABLE records(id INTEGER); PRAGMA user_version=1;")},
	}
	schema := Schema{Name: "样例库", Tables: []string{"records"}, Migrations: files}
	db, err := schema.Open(ctx, path, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO records VALUES(7)"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	// 先执行成功的 002，再让 003 失败。数据、结构和版本号应一起退回 001。
	files["migrations/002.sql"] = &fstest.MapFile{Data: []byte("ALTER TABLE records ADD COLUMN label TEXT; UPDATE records SET id=8; PRAGMA user_version=2;")}
	for _, tc := range []struct{ name, sql string }{
		{"执行失败", "INSERT INTO missing VALUES(1);"},
		{"忘记更新版本号", "UPDATE records SET id=9;"},
		{"错误的版本号", "PRAGMA user_version=4;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files["migrations/003.sql"] = &fstest.MapFile{Data: []byte(tc.sql)}
			if got, err := schema.Open(ctx, path, true); err == nil {
				_ = got.Close()
				t.Fatal("不应成功")
			}
		})
	}
	files["migrations/003.sql"] = &fstest.MapFile{Data: []byte("UPDATE records SET label='ok'; PRAGMA user_version=3;")}
	if got, err := schema.Open(ctx, path, false); err == nil {
		_ = got.Close()
		t.Fatal("普通打开不应自动升级")
	}
	// 旧代码仍可打开证明 user_version 回滚；再次 ALTER 成功证明新列也已回滚。
	v1 := schema
	v1.Migrations = fstest.MapFS{"migrations/001.sql": files["migrations/001.sql"]}
	old, err := v1.Open(ctx, path, false)
	if err != nil {
		t.Fatal(err)
	}
	var id int
	if err := old.QueryRowContext(ctx, "SELECT id FROM records").Scan(&id); err != nil || id != 7 {
		t.Fatalf("原记录 = %d, %v", id, err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	current, err := schema.Open(ctx, path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer current.Close()
	var label string
	if err := current.QueryRowContext(ctx, "SELECT id,label FROM records").Scan(&id, &label); err != nil || id != 8 || label != "ok" {
		t.Fatalf("升级后记录 = %d %q, %v", id, label, err)
	}
	if got, err := v1.Open(ctx, path, true); err == nil {
		_ = got.Close()
		t.Fatal("旧版本应拒绝打开新版库")
	}
	other := schema
	other.Tables = []string{"not_records"}
	if got, err := other.Open(ctx, path, true); err == nil {
		_ = got.Close()
		t.Fatal("版本号相同也应拒绝打开其他类型的库")
	}
	delete(files, "migrations/002.sql")
	if got, err := schema.Open(ctx, path, true); err == nil {
		_ = got.Close()
		t.Fatal("迁移编号缺失时应拒绝启动")
	}
}
