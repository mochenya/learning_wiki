# Learning Wiki · Agent Guide

> 当前处于**设计定型、准备进入 Go 实现阶段**：仓库包含理念、领域原语、开发与 MCP 规范、写入 Schema 与样例，代码尚未初始化。

## 新会话必读（按顺序）

1. [docs/philosophy.md](docs/philosophy.md) — 核心洞察、已拍板的顶层边界、关键设计权衡与反目标
2. [docs/domain.md](docs/domain.md) — 2 节点 2 边原语、建模规范、局部更新不变量与提取预期
3. [docs/conventions.md](docs/conventions.md) — MCP/Schema `description` 写作规范、Agent 引导规则、Go 技术栈与验证闭环
4. [docs/upsert-session.schema.json](docs/upsert-session.schema.json) & [docs/upsert-concept.schema.json](docs/upsert-concept.schema.json) — 写入字段、枚举与精简 `description` 的**唯一真源**
5. [docs/examples/README.md](docs/examples/README.md) — 真实样例与回归验收夹具

## 协作与维护约定

- **单一真源**：调整写入字段、枚举或 `description` 时，以 `docs/*.schema.json`（进入代码后以 Go DTO struct tag 为源并通过单测同步）为准，同步更新 `docs/domain.md` 与 `docs/examples/`；不要在 Markdown 里重复抄写字段表。
- **遵循 Cut First 与 Harness 原则**：MCP 字段 `description` 保持极简英文电报体（≤ 15 tokens/字段），只写语义边界、更新方式或 ID 路由；机械规则全部下沉到 Go `Validate()` 自愈报错。
- **核心设计红线**：四层事实分离（AI 覆盖 / 用户关注 / 用户表达 / 疑惑）；表达坚持语义保真 + 语言整理，禁止推断掌握度或编造卡点；保持短字段控上下文。
- **Git 与草稿**：提交遵循 Conventional Commits。根目录 `session-wiki-prototype.md` 为本地历史草稿（已在 `.git/info/exclude` 忽略），不要修改或纳入提交。
