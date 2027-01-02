# CLI 与 MCP 接口契约

实际使用路径见[使用指南](usage.md)，模块边界见[项目指南](../AGENTS.md)与[后端指南](agents/backend.md)，浏览器端接口见[Web API v1](web-api.md)。写入字段以 [Session Schema](upsert-session.schema.json) 和 [Concept Schema](upsert-concept.schema.json) 为准。

## 八个业务用例

两个入口共享请求、结构化结果、校验和错误。下表 `?` 表示可选，`page` 表示 `limit?`、`cursor?`。MCP 只注册下列工具。

| MCP Tool | CLI（省略 learningwiki） | 输入 | 输出 |
|---|---|---|---|
| `get_context` | `context <query>` | `query, source?, limit?` | `ContextResult` |
| `list_sessions` | `session list` | `query?, concept_id?, source?, from?, to?, page` | `Page<SessionSummary>` |
| `get_session` | `session get <id>` | `id` | `SessionDetail` |
| `upsert_session` | `session upsert` | [Session 请求](upsert-session.schema.json) | `SessionResult` |
| `find_concepts` | `concept list`、`concept find <query>` | `query?, parent_id?, level?, page` | `Page<ConceptSummary>` |
| `get_concept` | `concept get <id>` | `id` | `ConceptDetail` |
| `upsert_concept` | `concept upsert` | [Concept 批次](upsert-concept.schema.json) | `{"results":[{"id":"rust","action":"unchanged"}]}` |
| `list_doubts` | `doubt list` | `concept_id?, status?, page` | `Page<DoubtSummary>` |

## 查询和读取模型

- ID 是非空字符串。外部 `source.session_id` 与 Wiki 的 `id` 各自独立。来源过滤按 provider 和提供的定位符精确匹配。仅 provider 可筛选平台，无法据此判定同一对话。
- `Page<T>` 形如 `{"items":[],"next_cursor":"…"}`。游标不透明，沿用原过滤条件，末页省略 `next_cursor`。列表默认 20 条，上限 100。越界返回参数错误。无命中返回空数组。查询时间为带时区的 RFC 3339，区间左闭右开。
- 会话时间线按 `started_at` 倒序，缺失时以 `created_at` 参与过滤和排序，响应仍省略未知的 `started_at`。并列按 Wiki ID 升序。概念过滤包含后代、按会话去重。疑惑沿用会话排序，再按原位置。多条件取交集。
- `list_sessions` 和 `list_doubts` 从上页最后一项的时间、会话 ID 和疑惑位置续读，仍接受旧版偏移游标。翻页期间新增排在前面的会话不会挤动后续页。各页独立读取，若修改已有记录的排序时间或筛选字段，请从第一页重新查询。
- `find_concepts` 无关键词时列目录，关键词匹配 ID、标题和别名，`parent_id` 只看直接子级。精确命中优先，同级按 ID 排序。`level` 沿用 Concept 枚举。

### 学习入口

[预期返回样例](examples/rust.context.json)展示三类信息。

1. `concepts` 是精简目录，每项含 `id, title, level, parent_ids`。小库可返回全目录，大库优先匹配项、命中会话的直接概念及必要父级。`concepts_truncated` 表示存在未返回的概念。未命中且目录有省略时，再按需查找。
2. `sessions` 按问题相关性返回概览，默认 3 条，上限 10。无关项不补足。检索可命中表达或疑惑，输出按会话分组。
3. `source_sessions` 仅在有可靠来源定位符时列同一对话的 `{id,title}` 候选，否则为空数组。同一来源可有多条主线，不能自动选择更新目标。

`get_context` 不分页。查看更多记录或概念时使用对应列表。`limit` 仅限制主题命中的会话数。

### 概览与详情

| 模型 | 返回规则 |
|---|---|
| `SessionSummary` | `id, title, started_at?`，完整的短列表 `ai_covered_range, user_focus_range`，以及 `user_expressions`、`open_doubts` |
| `SessionDetail` | [完整记录](examples/rust.detail.json)，含表达 ID、所有疑惑与引用、来源、时间、概述和直接关联。排除仅用于请求的 `new_concepts` |
| `ConceptDetail` | 概念完整内容、直接子级 `children`（精简概念数组）、去重聚合的 `session_count` 和直接共现 `related`（`{id,title,count}` 数组）。时间线按需查 `list_sessions` |
| `DoubtSummary` | `session_id, session_title, doubt` 及有引用时的 `expression`。`doubt` 与 `expression` 保留原有局部 ID。`status` 为状态数组，默认只含 `unresolved`、`partial`，`unknown` 单查 |

概览只选 0～2 条原有表达，每项只含 `kind, statement`。有关键词时取最相关的表达，无关键词时取最近两条，展示时恢复原顺序。`open_doubts` 统计整场 `unresolved` 和 `partial`。概览不能作为补丁底稿。完整内容以详情为准。

## 写入结果与重试

会话新建省略 `id`，更新使用已有 Wiki ID。[联合创建样例](examples/pod.create.json)展示父子声明与直接关联的区别。规则见[领域不变量](domain.md)。成功示例为

```json
{"id":"s-pod-01","action":"created","created_concepts":["kubernetes","kubernetes-pod"]}
```

`action` 取 `created`、`updated` 或 `unchanged`，描述目标记录。无新概念时省略 `created_concepts`，有新增时只列本次实际创建的 ID。写入结果不回显正文。概念批次按请求顺序返回每项结果，整批同成同败。

- 重复相同补丁且没有中间变更时返回 `unchanged`，不更新时间。缺省 ID 的创建没有幂等保证。超时先按来源、标题和时间核对，必要时读详情。结果仍不确定时停止，避免盲重试。
- V1 不增加 `request_id` 或版本字段。事务内重读最新状态再合并。并发替换同一字段仍可能覆盖较早提交，更新前读详情，保持补丁最小化。

## 错误与传输

业务错误示例为

```json
{"code":"EXPRESSION_CONFLICT","field":"user_expressions[0].id","message":"Existing statement differs.","hint":"Keep e1 and append a new revision."}
```

| 类别 | 调用方处理 |
|---|---|
| `INVALID_INPUT`、`INVALID_REFERENCE` | 按 `field` 与 `hint` 修复非法值或引用 |
| `SESSION_NOT_FOUND`、`CONCEPT_NOT_FOUND` | 重新定位记录或声明缺失概念 |
| `EXPRESSION_CONFLICT`、`CONCEPT_CONFLICT`、`CONCEPT_CYCLE` | 读取已有定义，保留旧判断，处理同名异义或修正父级 |
| `INTERNAL_ERROR` | 不暴露 SQL、路径或凭据。先核对写入结果 |

MCP 将业务失败作为 `isError: true` 的工具结果，附可读修复提示。协议错误沿用 JSON-RPC。HTTP 缺失或错误凭据返回 401 和 `WWW-Authenticate: Bearer`（启用 OAuth 资源服务器模式时附带 `resource_metadata` 并公开 `/.well-known/oauth-protected-resource` 及 `/mcp` 后缀元数据），权限 scope 不足或拒绝的 Host/Origin 返回 403。CLI 成功退出 0，失败非零，`--json` 成功结果写 stdout，错误对象写 stderr。日志不得污染机器输出。

## CLI 专有交互

- 选项映射为 `--query`、`--concept`、`--parent`、`--level`、`--from`、`--to`、`--limit`、`--cursor`，`--status` 可重复。来源用 `--provider` 配合 `--source-session-id` 或 `--source-url`。写入从 stdin 或 `--file <path>` 读取单个 JSON 对象，`-` 表示 stdin。
- `concept tree` 遍历目录页并在本机构建多父级树。`--json` 返回去重概念数组和原有父级 ID，避免复制子树。默认终端展示可精简，业务命令的 `--json` 遵循上表。
- 本地 `session upsert --dry-run` 复用完整校验与合并，事务回滚，返回预计动作与变化路径，不分配可供后续使用的持久 ID。远程模式明确报不支持，禁止退化成真实写入。
- `init`、`config path/show`、`auth generate`、`mcp stdio/http`、`web`、`doctor`、`backup`、`version`、`update` 只在 CLI 提供，详见[部署](usage.md)。
