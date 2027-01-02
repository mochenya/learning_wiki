package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"learningwiki/internal/app"
	"learningwiki/internal/domain"
)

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

func (p *printer) tree(rows []app.ConceptSummary) {
	children := map[string][]app.ConceptSummary{}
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

func decode[T any](v any) (T, error) {
	if value, ok := v.(T); ok {
		return value, nil
	}
	var out T
	b, err := json.Marshal(v)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(b, &out)
	return out, err
}

func displayPage[T any](p *printer, v any, render func(T)) error {
	page, err := decode[app.Page[T]](v)
	if err != nil {
		return err
	}
	if len(page.Items) == 0 {
		p.println("没有匹配记录")
	}
	for _, item := range page.Items {
		render(item)
	}
	if page.NextCursor != "" {
		p.println("下一页 --cursor", page.NextCursor)
	}
	return p.err
}

func display(w io.Writer, action string, v any, structured bool) error {
	if structured {
		return json.NewEncoder(w).Encode(v)
	}
	if text, ok := v.(string); ok {
		_, err := fmt.Fprintln(w, text)
		return err
	}
	if action == "show" {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	p := &printer{w: w}
	switch action {
	case "tree":
		rows, err := decode[[]app.ConceptSummary](v)
		if err != nil {
			return err
		}
		p.tree(rows)
	case "get_context":
		data, err := decode[app.ContextResult](v)
		if err != nil {
			return err
		}
		for _, item := range data.Concepts {
			p.printf("概念  %s [%s]\n", item.Title, item.ID)
		}
		if data.ConceptsTruncated {
			p.println("仅展示部分概念，可用 concept find 继续查找")
		}
		for _, s := range data.SourceSessions {
			p.printf("同一来源  %s [%s]\n", s.Title, s.ID)
		}
		for _, s := range data.Sessions {
			p.sessionSummary(s)
		}
		if len(data.Sessions) == 0 {
			p.println("没有相关记录")
		}
	case "get_session":
		data, err := decode[domain.Session](v)
		if err != nil {
			return err
		}
		p.session(data)
	case "get_concept":
		data, err := decode[app.ConceptDetail](v)
		if err != nil {
			return err
		}
		p.printf("%s [%s] · %d 条会话\n%s\n%s\n", data.Title, data.ID, data.SessionCount, data.Summary, data.Body)
		for _, c := range data.Children {
			p.printf("子概念  %s [%s]\n", c.Title, c.ID)
		}
		for _, c := range data.Related {
			p.printf("共现  %s × %d\n", c.Title, c.Count)
		}
	case "upsert_session":
		data, err := decode[app.SessionResult](v)
		if err != nil {
			return err
		}
		if data.Preview {
			p.println("仅预览", strings.Join(data.Fields, ", "))
		}
		p.println(data.Action, data.ID)
		if len(data.Created) > 0 {
			p.println("新概念", strings.Join(data.Created, ", "))
		}
	case "upsert_concept":
		data, err := decode[app.ConceptBatchResult](v)
		if err != nil {
			return err
		}
		for _, r := range data.Results {
			p.println(r.Action, r.ID)
		}
	case "list_sessions":
		return displayPage(p, v, func(item app.SessionSummary) {
			p.printf("%s  %s  %s  待解决 %d\n", item.Started, item.ID, item.Title, item.OpenDoubts)
		})
	case "list_doubts":
		return displayPage(p, v, func(item app.DoubtSummary) {
			p.printf("[%s] %s  %s/%s  %s\n", item.Doubt.Status, item.SessionTitle, item.SessionID, item.Doubt.ID, item.Doubt.Point)
			if item.Expression != nil {
				p.println("我的表达（经整理）", item.Expression.Statement)
			}
		})
	case "find_concepts":
		return displayPage(p, v, func(item app.ConceptSummary) {
			p.println(item.ID, item.Title)
		})
	default:
		return fmt.Errorf("不支持的输出动作: %s", action)
	}
	return p.err
}

func (p *printer) session(s domain.Session) {
	p.printf("\n%s [%s] %s\n", s.Title, s.ID, s.Started)
	p.println("来源", s.Source.Provider, s.Source.SessionID, s.Source.URL)
	p.println("创建", s.Created, "更新", s.Updated)
	if s.Recap != "" {
		p.println(s.Recap)
	}
	p.println("AI 讲解", strings.Join(s.Covered, " · "))
	p.println("我的关注", strings.Join(s.Focus, " · "))
	for _, e := range s.Expressions {
		p.printf("我的表达（经整理） [%s] %s %s\n", e.Kind, e.ID, e.Statement)
	}
	for _, d := range s.Doubts {
		p.printf("疑惑 [%s] %s %s %s\n", d.Status, d.ID, d.Point, d.Resolution)
		if d.Ref != "" {
			p.println("关联表达", d.Ref)
		}
	}
	for _, c := range s.Links {
		p.println(c.ID, c.Note)
	}
}

func (p *printer) sessionSummary(s app.SessionSummary) {
	p.printf("\n%s [%s] %s\n", s.Title, s.ID, s.Started)
	if s.OpenDoubts > 0 {
		p.println("待解决", s.OpenDoubts)
	}
	p.println("AI 讲解", strings.Join(s.Covered, " · "))
	p.println("我的关注", strings.Join(s.Focus, " · "))
	for _, e := range s.Expressions {
		p.printf("我的表达（经整理） [%s] %s\n", e.Kind, e.Statement)
	}
}
