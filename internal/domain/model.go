// Package domain 定义学习记录的合并和概念图约束。
package domain

import "fmt"

// Problem 携带可供调用方定位和修复的业务错误。
type Problem struct {
	Code    string `json:"code"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
}

// Error 将字段和修复提示合并为终端可读的消息。
func (p *Problem) Error() string {
	return fmt.Sprintf("%s %s: %s %s", p.Code, p.Field, p.Message, p.Hint)
}

// Invalid 标记请求字段不符合约束。
func Invalid(field, msg string) error {
	return &Problem{"INVALID_INPUT", field, msg, "请检查字段和取值。"}
}

// Missing 提示调用方如何补全缺失的概念引用。
func Missing(field, id string) error {
	return &Problem{"CONCEPT_NOT_FOUND", field, "概念不存在 " + id, "用 find_concepts 查找或声明缺失的概念。"}
}

// Source 标识外部对话，同一来源可以包含多条学习主线。
type Source struct {
	Provider  string `json:"provider"`
	URL       string `json:"url,omitempty"`
	SessionID string `json:"session_id,omitempty"`
}

// Expression 保留用户当时的判断，ID 仅在本场有效。
type Expression struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Statement string `json:"statement"`
}

// Doubt 可通过 Ref 引用同一会话的表达。
type Doubt struct {
	ID         string `json:"id"`
	Point      string `json:"point"`
	Status     string `json:"status"`
	Ref        string `json:"ref,omitempty"`
	Resolution string `json:"resolution,omitempty"`
}

// Link 描述会话与专题的直接关联。
type Link struct {
	ID   string `json:"id"`
	Note string `json:"note,omitempty"`
}

// Times 由服务维护，与实际学习时间分开。
type Times struct {
	Created string `json:"created_at"`
	Updated string `json:"updated_at"`
}

// Session 表示一段可跨天续接的学习主线。
type Session struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Started     string       `json:"started_at,omitempty"`
	Source      Source       `json:"source"`
	Recap       string       `json:"recap"`
	Covered     []string     `json:"ai_covered_range"`
	Focus       []string     `json:"user_focus_range"`
	Expressions []Expression `json:"user_expressions"`
	Doubts      []Doubt      `json:"doubts"`
	Links       []Link       `json:"concepts"`
	Times
}

// Concept 表示稳定 ID 标识的领域或专题。
type Concept struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Level   string   `json:"level"`
	Parents []string `json:"parent_ids"`
	Aliases []string `json:"aliases"`
	Summary string   `json:"summary,omitempty"`
	Body    string   `json:"body,omitempty"`
	Times
}

// Graph 按概念 ID 保存完整的多父级归属关系。
type Graph map[string]Concept
