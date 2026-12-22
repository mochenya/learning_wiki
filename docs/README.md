# Learning Wiki · V1 设计入口

> 2026-12-21 | 设计阶段。仓库目前提供领域模型、写入契约和样例。CLI、MCP 和存储尚未实现。

用户平时会在 ChatGPT、Codex 等客户端围绕同一问题连续追问。希望 Agent 在学习时主动找到相关旧记录，沿着当前问题继续讲。一段讨论告一段落时，Agent 整理并创建或更新学习记录。用户不需要另开笔记软件、逐条做题或维护掌握度。

**新会话先读本页、[领域模型](domain/README.md) 和 [样例导读](examples/README.md)。** 想看一条记录的实际信息密度，直接打开 [Rust 样例](examples/rust.create.json)。[早期原型](../session-wiki-prototype.md) 保留了设计演变和反目标。遇到字段冲突，使用本目录的 V1 约定。

## 按任务查阅

| 要解决的问题 | 看哪里 |
|---|---|
| 为什么要记录用户的表达和质疑？有哪些研究依据？ | [理念与研究](principles.md) |
| Session 如何划分？Concept 如何维护？时间和疑惑如何解释？ | [领域模型与关系图](domain/README.md) |
| 怎样把口语整理成独立可读的陈述，避免夸大？ | [提取与写作规范](domain/writing.md) |
| MCP 的字段类型、description、枚举和必填项如何定义？ | [upsert_session JSON Schema](domain/upsert-session.schema.json) |
| CLI 与 MCP 怎样共享逻辑？创建、更新、检索怎么走？ | [架构与工具契约](architecture.md) |
| 真实截图里有哪些判断依据？写入和局部读取有何区别？ | [样例、预期与反例](examples/README.md) |

## 已对齐的设计

1. **围绕学习主线归档。** 同一外部对话可拆成多条 Session，连续几天讨论同一问题也可以只记一条。V1 每条记录有一个来源。
2. **图里只有两类节点和两类关系。** Session 记录经历，Concept 积累知识。SessionLink 关联两者，part_of 组织多父级概念。专题间的联系从会话共现推导。
3. **覆盖、关注、表达、疑惑分开写。** AI 讲过的内容不能直接算作用户的关注或能力。疑惑和表达都可为空。原文、AI 反馈、用户自己的认识要分清。
4. **用户表达允许整理。** 用第一人称补全技术对象，保留错误判断和不确定语气。用固定行为枚举约束提取，禁止自动评分或推断精通程度。
5. **只记学习起点和记录维护时间。** 已知起点用带时区的 `started_at`。服务端管理 `created_at`、`updated_at`。对话可以随时续接，不设结束时间。
6. **按 Session 写入，按问题读取。** 默认取简短命中项，必要时加载个别表达、疑惑和出处。完整对话留在来源平台。
7. **先支持自然对话。** 保留轻量预览和纠正机会，不建审批流、复习调度器、手工语义边、独立日报表或复杂鉴权系统。

## 旧术语如何对应

| 原型或讨论中出现过的名字 | 当前写法 |
|---|---|
| `platform + source_url`、`sources[]`、多层 locator | `source.provider` 加可选 `url`、`session_id` |
| `date`、讨论结束时间 | `started_at` 可省略，记录创建和修改时间由服务端填写 |
| `exchanges[]`、`understanding[]`、`quote + context` | `user_expressions[].statement`，语义整理，不能用引号冒充逐字摘录 |
| `kinds[]`、`ai_feedback` | 每段选择一个主要 `kind`。必要的纠正写在疑惑的 `resolution` |
| `links[]`、`concept_id` | Session 中使用 `concepts[].id` 和 `note`，概念层级用 `parent_ids[]` |
| 三种疑惑状态 | 增加 `unknown`，用于回答已有但反馈不足的情况 |
| `record_session` | 统一称为 `upsert_session`，支持创建与局部更新 |

## 接续工作

**实现建议**见[架构页](architecture.md)。优先做一条真实路径：检索旧案例 → 生成输入 → 用户快速查看 → 写入 → 继续追问并更新 → 按新问题读取。用样例验证语言质量和引用一致性。

**仍待选择**的有技术栈、持久化文件布局、客户端如何识别讨论收尾、跨 Session 疑惑引用的最终编码、首次写入的重试策略。Markdown + Git 配合 SQLite 是优先评估的方案。网页端首先指现有聊天入口，自建前端、Obsidian 兼容和 Codex 历史读取均可后置。

改动字段时，同步修改领域说明、Schema、样例与读写契约。若使用代码模型生成 Schema，指定唯一维护源，以免 CLI 与 MCP 各自演进。
