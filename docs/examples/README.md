# 样例与验收夹具（Examples）

[设计理念](../philosophy.md) · [领域原语](../domain.md) · [开发规范](../conventions.md) · [Session Schema](../upsert-session.schema.json) · [Concept Schema](../upsert-concept.schema.json)

本目录的 JSON 同时作为语义示范与后续最小验收测试夹具。其中时间（部分缺省秒位或省略）、Wiki ID 与 Codex 数据为演示/模拟值；字段约束以 [upsert-session.schema.json](../upsert-session.schema.json) 为准。

## 样例清单

| 文件 | 用途 | 覆盖的关键规则 |
|---|---|---|
| [concepts.json](concepts.json) | Concept 目录（4 Domain + 5 Topic） | 多父级 DAG（`rust-memory-layout` 同时归属 `rust` 与 `computer-systems`）、别名与专题正文 |
| [rust.create.json](rust.create.json) | 完整创建请求 | 复述 / 推理 / 预测三类表达、口语补全指代、AI 纠偏但反馈不足标 `unknown` |
| [rust.context.json](rust.context.json) | `get_context` 局部命中 | 面对 `&mut self` 新问题时，仅召回相关的字段预测（`e3`）与疑惑（`d2`），不倾倒整条记录 |
| [stack.create.json](stack.create.json) | 完整创建请求（续接前） | 自我怀疑不贴能力标签（`self_report`）、主动区分概念标 `resolved`、AI 答偏标 `unresolved` |
| [stack.update.json](stack.update.json) | `upsert_session` 局部补丁 | 整组替换 `ai_covered_range`、追加 `e4`（`challenge`）、同次更新 `d2` 并引用 `e4`、状态由 `unresolved` → `unknown` |
| [docker.create.json](docker.create.json) | 极简创建请求 | 省略不确定的 `started_at`、允许 `user_expressions: []` 与 `doubts: []`、不把学习计划写成已学 |
| [agent-memory.create.json](agent-memory.create.json) | 另一来源创建请求 | `codex` + `session_id` 来源形状、用户主动调整想法记 `revision` 与 `partial` |

## 核心验收预期

- **增量合并**（`stack.create.json` + `stack.update.json`）：保留原 `started_at` 与 `source`；`ai_covered_range` 替换为 6 项；表达累计 `e1~e4`（4 条）；`d1` 保持 `resolved`，`d2` 变为 `unknown` 并指向 `e4`；重复提交同一补丁返回 `unchanged`；默认未解决疑惑账本不再列出 `d1/d2`。
- **共现统计**（导入上述记录后）：`rust-memory-layout` 可反查 Rust 与栈与堆 2 条 Session；与 `rust-ownership-borrowing` 直接共现为 `1`，与 `stack-heap-memory` 直接共现为 `1`（不因共同父级增加共现）。
- **三层校验**：Schema 检查输入形状 → 业务层拒绝悬空 `ref`、重复表达 ID、目标不存在的补丁、缺失父级和环路 → 人工对照原对话排除“已掌握/已完全理解”等越界表述。
