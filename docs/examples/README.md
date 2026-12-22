# 示例与验收夹具

[使用流程](../usage.md) · [接口契约](../api.md) · [Session 写入](../upsert-session.schema.json) · [Concept 写入](../upsert-concept.schema.json)

示例包含模拟时间、来源和 Wiki ID。创建请求不带 Wiki ID。测试可注入固定时钟和 ID 生成器，手工演练用实际返回的 ID 替换补丁中的示例值。

| 文件 | 用途与预期 |
|---|---|
| [concepts.json](concepts.json) | 目录快照，4 个 Domain、5 个 Topic。`rust-memory-layout` 有两个父级。导入测试前移除服务端字段 `updated_at`，用 `{"concepts": [...]}` 包装 |
| [rust.create.json](rust.create.json) | 复述、推理和预测。AI 已解释但没有用户反馈，两条疑惑都是 `unknown` |
| [rust.context.json](rust.context.json) | `get_context` 输出。以「Rust 结构体字段借用 user.name 和 user.age」检索，`limit=1`，概念候选预算设为 4。概览仅选中预测 e3，隐藏表达 ID 和疑惑详情，待解决数为 0。目录有省略 |
| [rust.detail.json](rust.detail.json) | `get_session` 输出。查看所有表达以及 d2 对 e3 的引用，完整保留来源和时间 |
| [stack.create.json](stack.create.json) | 自我怀疑保留不确定语气，主动区分概念记为 `resolved`，AI 答偏记为 `unresolved` |
| [stack.update.json](stack.update.json) | 续接同一主线，补丁同时追加 e4 并更新 d2 |
| [docker.create.json](docker.create.json) | 起始时间未知，两组证据为空，保留学习计划的语气 |
| [agent-memory.create.json](agent-memory.create.json) | 用外部线程 ID 找回当前来源，保留用户修正和 `partial` 疑惑 |
| [pod.create.json](pod.create.json) | 空库联合创建。子级在前，父级在后，仅直接关联 Topic |

## 端到端验收

1. 在独立临时库载入概念目录，写入 Rust、栈、Docker 和 Agent 记录。CLI 的 `--json` 与 MCP 结构化结果使用同一契约。对照 Rust 概览和详情，确认没有把 AI 的结论当作用户的判断。
2. 对栈记录应用补丁。保留原 `started_at` 与 `source`，AI 覆盖列表替换为 6 项，表达依序为 e1～e4。d1 保持 `resolved`，d2 转为 `unknown` 并指向 e4。重复补丁返回 `unchanged` 且更新时间不动。默认疑惑列表排除这两条，单查 `unknown` 可见 d2。
3. `rust-memory-layout` 反查两条会话，与 `rust-ownership-borrowing`、`stack-heap-memory` 各直接共现 1 次。向上聚合时同一会话只出现一次。短词「栈」「借用」均可检索。
4. 在另一空库提交 Pod 样例，返回 `created` 和两个新增概念 ID。预置一致父级后重新在独立库创建，只报告新 Topic。直接关联只有一条。用实际 Session ID 续写时也能补建新概念。
5. 每个反例独立运行。给新概念传 `body` 应在输入层失败。改成同 ID 异义、缺父级、父子环或悬空表达引用，应在业务层失败。模拟保存 Session 或索引失败，验证概念、边、会话、索引全部回滚。另测非法 null、缺失目标、仅 ID 补丁和覆盖旧表达。
6. 人工对照原话检查主语、条件、语气和证据。结构验证无法证明语义保真。
