// Package sqlite 维护本地学习库及其检索索引。
package sqlite

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"learningwiki/internal/domain"
	_ "modernc.org/sqlite"
)

//go:embed 001.sql
var initial string

// Store 管理同一数据库的连接与事务。
type Store struct{ db *sql.DB }

// Tx 只在 Transact 的回调期间有效。
type Tx struct{ tx *sql.Tx }

func create(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	return f.Close()
}

// Open 打开已有库，仅当 init 为真时允许初始化空库。
func Open(ctx context.Context, path string, init bool) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uriPath := filepath.ToSlash(abs)
	if volume := filepath.VolumeName(abs); volume != "" {
		if len(volume) != 2 || volume[1] != ':' {
			return nil, errors.New("学习库需要本地盘符路径，不支持 UNC 或设备路径")
		}
		// SQLite 要求盘符位于 URI 路径内，不能将 C: 解析成主机名。
		uriPath = "/" + uriPath
	}
	if init {
		if err = os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
			return nil, err
		}
		if err = create(abs); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	uri := url.URL{Scheme: "file", Path: uriPath}
	db, err := sql.Open("sqlite", uri.String()+"?mode=rw&_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	store := &Store{db}
	err = store.Transact(ctx, !init, false, func(tx *Tx) error {
		var version int
		if err := tx.tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
			return err
		}
		if version == 1 {
			return nil
		}
		if version != 0 || !init {
			return fmt.Errorf("数据库版本 %d 不兼容，请检查路径或运行 learningwiki init", version)
		}
		var count int
		if err := tx.tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master").Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return errors.New("拒绝初始化已有数据的未知库")
		}
		_, err := tx.tx.ExecContext(ctx, initial)
		return err
	})
	if err == nil && init {
		_, err = db.ExecContext(ctx, "PRAGMA journal_mode=WAL")
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

// Close 释放连接池，不删除数据库文件。
func (s *Store) Close() error { return s.db.Close() }

// Ping 执行轻量级查询确认学习库当前可访问，适合高频就绪探针。
func (s *Store) Ping(ctx context.Context) error {
	var ok int
	return s.db.QueryRowContext(ctx, "SELECT 1").Scan(&ok)
}

// Check 验证外键约束与全文索引是否可用。
func (s *Store) Check(ctx context.Context) error {
	var ok int
	if err := s.db.QueryRowContext(ctx, "SELECT (SELECT foreign_keys FROM pragma_foreign_keys) AND NOT EXISTS(SELECT 1 FROM pragma_foreign_key_check) AND EXISTS(SELECT count(*) FROM search)").Scan(&ok); err != nil {
		return err
	}
	if ok != 1 {
		return errors.New("外键或全文索引检查失败")
	}
	return nil
}

// Backup 将一致性快照写入新文件，拒绝覆盖。
func (s *Store) Backup(ctx context.Context, path string) error {
	if err := create(path); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path)
	if err != nil {
		os.Remove(path)
	}
	return err
}

// Transact 在回调成功后提交。预览模式和回调失败均回滚。
func (s *Store) Transact(ctx context.Context, readOnly, dry bool, fn func(*Tx) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: readOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(&Tx{tx}); err != nil {
		return err
	}
	if dry {
		return tx.Rollback()
	}
	return tx.Commit()
}

func rowsOf[T any](ctx context.Context, t *Tx, query string, args ...any) ([]T, error) {
	rows, err := t.tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var data []byte
		var v T
		if err = rows.Scan(&data); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Graph 返回当前事务可见的完整概念图。
func (t *Tx) Graph(ctx context.Context) (domain.Graph, error) {
	list, err := rowsOf[domain.Concept](ctx, t, "SELECT data FROM concepts")
	g := domain.Graph{}
	for _, c := range list {
		g[c.ID] = c
	}
	return g, err
}

// Session 按 Wiki ID 读取详情，缺失时返回 SESSION_NOT_FOUND。
func (t *Tx) Session(ctx context.Context, id string) (domain.Session, error) {
	var s domain.Session
	var data []byte
	err := t.tx.QueryRowContext(ctx, "SELECT data FROM sessions WHERE id=?", id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return s, &domain.Problem{Code: "SESSION_NOT_FOUND", Field: "id", Message: "找不到会话", Hint: "用 list_sessions 查找 Wiki ID。"}
	}
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(data, &s)
	return s, err
}

// SaveConcept 同步节点和父级关系，父级外键在提交时检查。
func (t *Tx) SaveConcept(ctx context.Context, c domain.Concept) error {
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(ctx, "INSERT INTO concepts VALUES(?,?) ON CONFLICT(id) DO UPDATE SET data=excluded.data", c.ID, string(data))
	if err != nil {
		return err
	}
	if _, err = t.tx.ExecContext(ctx, "DELETE FROM concept_parents WHERE child=?", c.ID); err != nil {
		return err
	}
	for _, p := range c.Parents {
		if _, err = t.tx.ExecContext(ctx, "INSERT INTO concept_parents VALUES(?,?)", c.ID, p); err != nil {
			return err
		}
	}
	return nil
}

// SaveSession 同步记录、直接关联和全文索引，失败时由调用方回滚。
func (t *Tx) SaveSession(ctx context.Context, s domain.Session) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	var row int64
	err = t.tx.QueryRowContext(ctx, "INSERT INTO sessions VALUES(?,?) ON CONFLICT(id) DO UPDATE SET data=excluded.data RETURNING rowid", s.ID, string(data)).Scan(&row)
	if err != nil {
		return err
	}
	if _, err = t.tx.ExecContext(ctx, "DELETE FROM session_concepts WHERE session_id=?", s.ID); err != nil {
		return err
	}
	text := []string{s.Title, s.Recap}
	text = append(text, s.Covered...)
	text = append(text, s.Focus...)
	for _, e := range s.Expressions {
		text = append(text, e.Statement)
	}
	for _, d := range s.Doubts {
		text = append(text, d.Point, d.Resolution)
	}
	for _, link := range s.Links {
		if _, err = t.tx.ExecContext(ctx, "INSERT INTO session_concepts VALUES(?,?)", s.ID, link.ID); err != nil {
			return err
		}
		text = append(text, link.Note)
	}
	_, err = t.tx.ExecContext(ctx, "INSERT OR REPLACE INTO search(rowid,content) VALUES(?,?)", row, strings.Join(text, "\n"))
	return err
}

// Sessions 按来源过滤，检索词和直接关联概念之间取并集。
func (t *Tx) Sessions(ctx context.Context, terms, concepts []string, src domain.Source) ([]domain.Session, error) {
	query := "SELECT data FROM sessions"
	var where, alternatives []string
	var args []any
	for _, word := range terms {
		// trigram 对少于三个字符的词没有索引项。
		if utf8.RuneCountInString(word) < 3 {
			alternatives = append(alternatives, "rowid IN (SELECT rowid FROM search WHERE instr(lower(content),?)>0)")
			args = append(args, word)
		} else {
			alternatives = append(alternatives, "rowid IN (SELECT rowid FROM search WHERE search MATCH ?)")
			args = append(args, `"`+strings.ReplaceAll(word, `"`, `""`)+`"`)
		}
	}
	if len(concepts) > 0 {
		ids, _ := json.Marshal(concepts)
		alternatives = append(alternatives, "id IN (SELECT session_id FROM session_concepts WHERE concept_id IN (SELECT value FROM json_each(?)))")
		args = append(args, string(ids))
	}
	if len(alternatives) > 0 {
		where = append(where, "("+strings.Join(alternatives, " OR ")+")")
	}
	for _, pair := range [][2]string{{"provider", src.Provider}, {"session_id", src.SessionID}, {"url", src.URL}} {
		if pair[1] != "" {
			where = append(where, "json_extract(data,'$.source."+pair[0]+"')=?")
			args = append(args, pair[1])
		}
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	return rowsOf[domain.Session](ctx, t, query, args...)
}
