package webstate

import (
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"
)

func TestWebMigrationPreservesDevice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "web.db")
	data, err := migrations.ReadFile("migrations/001.sql")
	if err != nil {
		t.Fatal(err)
	}
	legacy := schema
	legacy.Migrations = fstest.MapFS{"migrations/001.sql": {Data: data}}
	db, err := legacy.Open(t.Context(), path, true)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(t.Context(), "INSERT INTO web_sessions VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)",
		"ws_1", HashSessionToken("test"), "local", "旧设备", "127.0.0.1", "127.0.0.1", 10, 20, 30)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		store, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		sess, ok, err := store.LookupSession(t.Context(), "test", []string{"local"}, time.Unix(25, 0))
		if err != nil || !ok || sess.DeviceName != "旧设备" || sess.UserAgent != "" || sess.ExpiresUnix != 30 {
			t.Fatalf("迁移后的会话 = %+v, %v", sess, err)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
