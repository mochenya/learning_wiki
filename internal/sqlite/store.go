// Package sqlite 维护本地学习库及其检索索引。
package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"unicode/utf8"

	"learningwiki/internal/dbutil"
	"learningwiki/internal/domain"
)

//go:embed migrations/*.sql
var migrations embed.FS

var schema = dbutil.Schema{
	Name: "学习库", Migrations: migrations,
	Tables: []string{"sessions", "concepts", "session_concepts", "concept_parents", "search"},
}

// Store 管理同一数据库的连接与事务。
type Store struct{ db *sql.DB }

// Tx 只在 Transact 的回调期间有效。
type Tx struct{ tx *sql.Tx }

// Open 打开学习库，仅显式 init 时允许创建或升级。
func Open(ctx context.Context, path string, init bool) (*Store, error) {
	db, err := schema.Open(ctx, path, init)
	if err != nil {
		return nil, err
	}
	return &Store{db}, nil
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
	if err := dbutil.Create(path); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path)
	if err != nil {
		_ = os.Remove(path)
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
