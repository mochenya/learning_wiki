package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"learningwiki/internal/domain"
)

type conceptRow struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Level   string   `json:"level"`
	Parents []string `json:"parent_ids"`
}

func tree(ctx context.Context, c caller) ([]conceptRow, error) {
	rows := []conceptRow{}
	args := map[string]any{"limit": 100}
	for {
		raw, _ := json.Marshal(args)
		out, err := c.Call(ctx, "find_concepts", raw, false)
		if err != nil {
			return nil, err
		}
		var page struct {
			Items []conceptRow
			Next  string `json:"next_cursor"`
		}
		b, err := json.Marshal(out)
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(b, &page); err != nil {
			return nil, err
		}
		rows = append(rows, page.Items...)
		if page.Next == "" {
			return rows, nil
		}
		args["cursor"] = page.Next
	}
}

// 多行输出只保留第一次写入错误，交由 display 返回给调用方。
type printer struct {
	w   io.Writer
	err error
}

func (p *printer) printf(format string, args ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintf(p.w, format, args...)
	}
}

func (p *printer) println(args ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintln(p.w, args...)
	}
}

func (p *printer) tree(rows []conceptRow) {
	children := map[string][]conceptRow{}
	for _, r := range rows {
		if len(r.Parents) == 0 {
			children[""] = append(children[""], r)
		}
		for _, p := range r.Parents {
			children[p] = append(children[p], r)
		}
	}
	expanded := map[string]bool{}
	var walk func(string, int)
	walk = func(parent string, level int) {
		for _, c := range children[parent] {
			label := c.Title
			if len(c.Parents) > 1 {
				label += " ↗"
			}
			p.printf("%s%s  [%s]\n", strings.Repeat("  ", level), label, c.ID)
			if !expanded[c.ID] {
				expanded[c.ID] = true
				walk(c.ID, level+1)
			}
		}
	}
	walk("", 0)
}

type sessionLabel struct {
	ID    string
	Title string
}

type conceptLabel struct {
	sessionLabel
	Note string
}

type view struct {
	domain.Session
	Action    string   `json:"action"`
	Added     []string `json:"created_concepts"`
	Fields    []string `json:"changed_fields"`
	Dry       bool     `json:"dry_run"`
	Open      int      `json:"open_doubts"`
	Items     []view
	Sessions  []view
	Sources   []sessionLabel `json:"source_sessions"`
	Concepts  []conceptLabel `json:"concepts"`
	Truncated bool           `json:"concepts_truncated"`
	Results   []view
	Next      string `json:"next_cursor"`
	Body      string
	Summary   string
	Children  []conceptRow
	Related   []struct {
		Title string
		Count int
	}
	Count        int    `json:"session_count"`
	SessionID    string `json:"session_id"`
	SessionTitle string `json:"session_title"`
	Doubt        domain.Doubt
	Expression   *domain.Expression
}

func display(w io.Writer, action string, v any, structured bool) error {
	if structured {
		return json.NewEncoder(w).Encode(v)
	}
	if text, ok := v.(string); ok {
		_, err := fmt.Fprintln(w, text)
		return err
	}
	p := printer{w: w}
	if action == "tree" {
		p.tree(v.([]conceptRow))
		return p.err
	}
	if action == "show" {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var data view
	if err = json.Unmarshal(b, &data); err != nil {
		return err
	}
	switch action {
	case "get_context":
		for _, item := range data.Concepts {
			p.printf("概念  %s [%s]\n", item.Title, item.ID)
		}
		if data.Truncated {
			p.println("仅展示部分概念，可用 concept find 继续查找")
		}
		for _, s := range data.Sources {
			p.printf("同一来源  %s [%s]\n", s.Title, s.ID)
		}
		for _, s := range data.Sessions {
			p.session(s)
		}
		if len(data.Sessions) == 0 {
			p.println("没有相关记录")
		}
	case "get_session":
		p.session(data)
	case "get_concept":
		p.printf("%s [%s] · %d 条会话\n%s\n%s\n", data.Title, data.ID, data.Count, data.Summary, data.Body)
		for _, c := range data.Children {
			p.printf("子概念  %s [%s]\n", c.Title, c.ID)
		}
		for _, c := range data.Related {
			p.printf("共现  %s × %d\n", c.Title, c.Count)
		}
	case "upsert_session":
		if data.Dry {
			p.println("仅预览", strings.Join(data.Fields, ", "))
		}
		p.println(data.Action, data.ID)
		if len(data.Added) > 0 {
			p.println("新概念", strings.Join(data.Added, ", "))
		}
	case "upsert_concept":
		for _, r := range data.Results {
			p.println(r.Action, r.ID)
		}
	default:
		if len(data.Items) == 0 {
			p.println("没有匹配记录")
		}
		for _, item := range data.Items {
			switch action {
			case "list_sessions":
				p.printf("%s  %s  %s  待解决 %d\n", item.Started, item.ID, item.Title, item.Open)
			case "list_doubts":
				p.printf("[%s] %s  %s/%s  %s\n", item.Doubt.Status, item.SessionTitle, item.SessionID, item.Doubt.ID, item.Doubt.Point)
				if item.Expression != nil {
					p.println("我的表达（经整理）", item.Expression.Statement)
				}
			default:
				p.println(item.ID, item.Title)
			}
		}
		if data.Next != "" {
			p.println("下一页 --cursor", data.Next)
		}
	}
	return p.err
}

func (p *printer) session(v view) {
	p.printf("\n%s [%s] %s\n", v.Title, v.ID, v.Started)
	if v.Source.Provider != "" {
		p.println("来源", v.Source.Provider, v.Source.SessionID, v.Source.URL)
		p.println("创建", v.Created, "更新", v.Updated)
	} else if v.Open > 0 {
		p.println("待解决", v.Open)
	}
	if v.Recap != "" {
		p.println(v.Recap)
	}
	p.println("AI 讲解", strings.Join(v.Covered, " · "))
	p.println("我的关注", strings.Join(v.Focus, " · "))
	for _, e := range v.Expressions {
		p.printf("我的表达（经整理） [%s] %s %s\n", e.Kind, e.ID, e.Statement)
	}
	for _, d := range v.Doubts {
		p.printf("疑惑 [%s] %s %s %s\n", d.Status, d.ID, d.Point, d.Resolution)
		if d.Ref != "" {
			p.println("关联表达", d.Ref)
		}
	}
	for _, c := range v.Concepts {
		p.println(c.ID, c.Note)
	}
}
