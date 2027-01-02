// Package domain 定义学习记录的合并和概念图约束。
package domain

import "strings"

// Problem 携带可供调用方定位和修复的业务错误。
type Problem struct {
	Code    string `json:"code" doc:"稳定的机器可读业务错误码"`
	Field   string `json:"field,omitempty" doc:"触发校验失败或冲突的具体字段路径"`
	Message string `json:"message" doc:"面向调用方的简短错误说明"`
	Hint    string `json:"hint,omitempty" doc:"建议的修复方向或下一步操作"`
}

// Error 将错误码、字段和修复提示合并为终端可读的消息。
func (p *Problem) Error() string {
	var b strings.Builder
	b.WriteString(p.Code)
	if p.Field != "" {
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(p.Field)
	}
	if p.Message != "" {
		if b.Len() > 0 {
			b.WriteString(": ")
		}
		b.WriteString(p.Message)
	}
	if p.Hint != "" {
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(p.Hint)
	}
	return b.String()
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
	Provider  string `json:"provider" doc:"外部对话来源平台标识，如 chatgpt、codex"`
	URL       string `json:"url,omitempty" doc:"网页端原始对话链接（匿名只读且启用脱敏时隐藏）"`
	SessionID string `json:"session_id,omitempty" doc:"Agent 端外部线程 ID（匿名只读且启用脱敏时隐藏）"`
}

// Expression 保留用户当时的判断，ID 仅在本场有效。
type Expression struct {
	ID        string `json:"id" doc:"本场会话内稳定的表达局部 ID，供 doubt.ref 引用"`
	Kind      string `json:"kind" enum:"self_report,restatement,reasoning,prediction,challenge,application,revision" doc:"可观察的表达行为类型（restatement、reasoning、prediction、challenge、revision 等）"`
	Statement string `json:"statement" doc:"经语言整理但语义保真的第一人称用户表达，保留原有误判与不确定语气"`
}

// Doubt 可通过 Ref 引用同一会话的表达。
type Doubt struct {
	ID         string `json:"id" doc:"本场会话内稳定的疑惑局部 ID"`
	Point      string `json:"point" doc:"具体卡点或疑惑问题"`
	Status     string `json:"status" enum:"unresolved,partial,resolved,unknown" doc:"疑惑状态：unresolved、partial、resolved 或 unknown（AI 已答但未见用户反馈）"`
	Ref        string `json:"ref,omitempty" doc:"指向本场 user_expressions[].id 的依据引用"`
	Resolution string `json:"resolution,omitempty" doc:"客观说明谁做了什么回应，不替用户宣称已掌握"`
}

// Link 描述会话与专题的直接关联。
type Link struct {
	ID   string `json:"id" doc:"直接关联的概念稳定 slug ID"`
	Note string `json:"note,omitempty" doc:"本次会话切入该概念的角度说明"`
}

// Times 由服务维护，与实际学习时间分开。
type Times struct {
	Created string `json:"created_at" format:"date-time" doc:"服务端维护的记录创建时间（RFC3339）"`
	Updated string `json:"updated_at" format:"date-time" doc:"服务端维护的最近更新时间（RFC3339）"`
}

// Session 表示一段可跨天续接的学习主线。
type Session struct {
	ID          string       `json:"id" doc:"学习会话稳定 Wiki ID"`
	Title       string       `json:"title" doc:"学习主线标题"`
	Started     string       `json:"started_at,omitempty" format:"date-time" doc:"已知的对话开始时间（RFC3339，未知时省略）"`
	Source      Source       `json:"source" doc:"外部对话来源信息"`
	Recap       string       `json:"recap" doc:"客观概述本次学习主线的推进过程"`
	Covered     []string     `json:"ai_covered_range" doc:"AI 在本次讨论中展开讲解的主题范围（不代表用户已掌握）"`
	Focus       []string     `json:"user_focus_range" doc:"用户真正追问和聚焦的局部问题范围"`
	Expressions []Expression `json:"user_expressions" doc:"按发生顺序保留的用户关键表达（只追加不覆写历史）"`
	Doubts      []Doubt      `json:"doubts" doc:"有对话依据的卡点与疑惑记录"`
	Links       []Link       `json:"concepts" doc:"本次会话直接关联的专题概念"`
	Times
}

// Concept 表示稳定 ID 标识的领域或专题。
type Concept struct {
	ID      string   `json:"id" doc:"概念稳定可读 slug，改名时不变"`
	Title   string   `json:"title" doc:"概念可读名称"`
	Level   string   `json:"level" enum:"domain,topic" doc:"概念层级：domain（顶层领域）或 topic（下属专题）"`
	Parents []string `json:"parent_ids" doc:"父级概念 ID 列表（多父级 DAG；domain 必为空）"`
	Aliases []string `json:"aliases" doc:"同义名与常用英文别名，用于检索和防重"`
	Summary string   `json:"summary,omitempty" doc:"一句话界定概念范围"`
	Body    string   `json:"body,omitempty" doc:"Markdown 专题正文，跨会话出现综合价值时维护"`
	Times
}

// Graph 按概念 ID 保存完整的多父级归属关系。
type Graph map[string]Concept
