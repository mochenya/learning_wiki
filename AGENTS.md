# Learning Wiki · Agent Guide

> 当前处于**设计阶段**：仓库包含理念、领域原语、写入 Schema 与样例，CLI / MCP / 存储尚未实现。

## 新会话必读（按顺序）

1. [docs/philosophy.md](docs/philosophy.md) — 核心洞察、已拍板的顶层边界、关键设计权衡与反目标
2. [docs/domain.md](docs/domain.md) — 2 节点 2 边原语、建模规范、局部更新不变量与提取预期
3. [docs/upsert-session.schema.json](docs/upsert-session.schema.json) — `Session` 写入字段、类型、枚举与 `description` 的**唯一真源**
4. [docs/examples/README.md](docs/examples/README.md) — 真实样例与验收夹具

## 协作与维护约定

- **单一真源**：调整 `Session` 字段、枚举或写作约束时，以 `docs/upsert-session.schema.json` 为准，并同步更新 `docs/domain.md` 与 `docs/examples/`；不要在 Markdown 里重复抄写字段表。
- **不把猜想写成规范**：未明确拍板的实现细节（具体代码目录、落盘布局、命令名、技术栈等）不要提前写死进设计文档。
- **核心设计红线**：四层事实分离（AI 覆盖 / 用户关注 / 用户表达 / 疑惑）；表达坚持语义保真 + 语言整理，禁止推断掌握度或编造卡点；保持短字段以控制查询上下文。
- **Git 与草稿**：提交遵循 Conventional Commits。根目录 `session-wiki-prototype.md` 为本地历史草稿（已在 `.git/info/exclude` 忽略），不要修改或纳入提交。
