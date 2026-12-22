# 开发与 MCP 规范（Conventions）

[设计理念](philosophy.md) · [领域原语](domain.md) · [Session Schema](upsert-session.schema.json) · [Concept Schema](upsert-concept.schema.json) · [样例](examples/README.md)

> 本文件约束后续代码、MCP 工具描述与 Agent 引导指令的写法。核心思想：**常驻上下文极度精简，机械规则下沉到 Go 确定性校验并用报错引导自愈（Harness Engineering）**。

---

## 一、MCP Tool 与 Schema `description` 语言规范（核心）

`tools/list` 每轮对话都会常驻进模型上下文。写描述遵循 **Cut First（先砍再留）**：删掉所有废话，直到再删就会写偏为止。

### 1. 四层职责切分（信息只放一层，绝不跨层复读）

| 层级 | 只放什么 | 常驻 Token |
|---|---|---|
| **① Go 类型 + JSON Schema** | `type`、`enum`、`required`、`additionalProperties: false` | 极低 |
| **② Tool `description` + `annotations`** | **动词+宾语**、何时用/何时不用、调用前置顺序；`readOnlyHint` 等 | 20～40 tokens/工具 |
| **③ Field `jsonschema` tag** | 代码猜不到的**语义红线 / 更新覆盖方式 / ID 来源路由** | **≤ 15 tokens/字段**（极高风险字段放宽至 ~20） |
| **④ Go `Validate()` 自愈报错** | 一切机械规则与修复指引（新建必填、外键、无环、禁覆写 `e1`） | **0（出错才触发）** |

### 2. 写什么 vs 不写什么（逐字段三刀减法）

| ✅ 要写进 `description` | ❌ 不要写进 `description` |
|---|---|
| **代码查不出来的语义边界**：如 `not AI's answer`、`unknown=AI answered, no user feedback yet` | **字段名/类型已自解释的内容**：如 `title`（标题）、`url`（链接）、`array of strings` |
| **易混枚举的判别点**：如只注 `challenge=questions AI, revision=updates own view` | **逐个翻译自解释枚举**：如 `self_report`、`reasoning`、`unresolved` 无需再解释 |
| **局部更新语义**：如 `replaces list`、`append-only by ID`、`merges by ID` | **机械校验规则**：如“新建时必填”、“小写正则”、“不可传 null”、“DAG 不能有环”（全部交给 Go 报错） |
| **ID 来源路由**：如 `Existing concept ID (from find_concepts/upsert_concept)` | **礼貌词与咆哮体**：禁用 `Please`、`MUST`、`NEVER`、`CRITICAL`（易致前沿模型过度触发或僵化） |
| **硬长度预算**：如 `(10-30c)`、`1-4 core concepts` | **在 Tool 描述里复述单字段用法**，或在字段里塞长段落教程 |

### 3. 语言与格式硬规则

- **用极简英文电报体写 Schema `description`**：比中文省 40%～50% tokens，且不影响模型按对话语言（中文）填写内容。
- **固定短句式**：`[核心语义/边界] ([长度]); [更新语义或来源路由].`
- **必配 MCP `annotations`**：读工具标 `readOnlyHint: true, idempotentHint: true, openWorldHint: false`；写工具标 `readOnlyHint: false, destructiveHint: false, idempotentHint: true, openWorldHint: false`。
- **保持前缀稳定**：工具列表与字段键序保持确定性，避免动态拼接易变文本，最大化命中 Prefix Cache；整个 MCP Server `tools/list` 总常驻预算控制在 **< 1,000 tokens**。

### 4. Go 自愈报错格式（Error as Remediation）

校验失败不返回笼统 `invalid argument`，统一使用导航式模板：

```text
{field_path} ({actual}): {reason}; {next_action_or_hint}
```

示例：
- `concepts[0].id ("rust-own"): not found; closest: ["rust-ownership-borrowing"]. Call find_concepts or upsert_concept first.`
- `user_expressions[0] ("e1"): already exists with different statement; keep "e1" and append a new item with kind="revision".`

---

## 二、引导调用方 Agent 的指令规范（MCP Instructions / Skill）

写给客户端 Agent 的使用指引遵循 4 条原则：
1. **Outcome-first + 讲清为什么**：说明目标形态与原因（例如“补全技术主语，因为新会话检索时看不到原对话”），不做冗长的分步推理微操。
2. **明确触发点与刹车点**：读——进入具体学习问题时调 1 次 `get_context`，同主题连续追问直接复用；写——一段讨论告一段落时先给简短预览再调 `upsert_*`，普通闲聊不触发。
3. **写明冲突优先级**：保住用户原判断与不确定语气 > 压缩字数。
4. **渐进式披露返回**：读工具默认只返轻量概念骨架或局部短切片，引用 ID 用可读 slug（不用裸 UUID）；仅在需要时按 ID 拉完整 `Session` 或 `Concept`。

---

## 三、已拍板的 Go 技术栈与工程边界

| 能力 | 选型 | 关键约定 |
|---|---|---|
| **运行时与入口** | **Go 单二进制**（同时提供 CLI 与 MCP Server） | `transport (cli/mcp) → app (WikiService) → domain`，`domain` 零外部依赖；CLI 与 MCP 共享全部 DTO、校验与用例 |
| **MCP & Schema** | `github.com/modelcontextprotocol/go-sdk`（`google/jsonschema-go`） | Go DTO struct + `jsonschema:"..."` tag 作为代码期唯一真源，单测守卫不与 `docs/*.schema.json` 漂移 |
| **CLI** | `github.com/spf13/cobra` | 统一提供 `--json` 输出 |
| **解析与校验** | `encoding/json`（`DisallowUnknownFields`）+ 轻量 `PatchField[T]` + 手写纯 Go `domain.Validate()` | 不用反射重型校验库；`PatchField[T]` 精确区分未传 vs 显式 `null`（拒收 `null`） |
| **V1 存储与检索** | `modernc.org/sqlite`（纯 Go 零 CGO）+ `database/sql` + 原生 SQL + **FTS5 (`trigram`)** | 单文件 ACID 事务，无 ORM；`trigram` 支持中英文子串检索；概念图全量读入内存算 DAG 环路与动态层级 |
| **V2 Embedding 预留** | 同库 SQLite `BLOB`（`float32` 向量）+ Go 内存余弦扫描 + `Embedder` 接口 | `Embedder` 对接 OpenAI 兼容 `/v1/embeddings`（V1 默认关闭），隔接口保留未来可替换性 |

---

## 四、验证与反向删减闭环

1. **端到端夹具回归**：以 [docs/examples/](examples/README.md) 7 份样例为最小回归测试集，验证 CLI 与 MCP 产出一致、增量补丁幂等（重复提交返回 `unchanged`）、非法输入均触发精准自愈报错。
2. **描述反向删减**：每次修改 Schema `description` 后拿真实样例实测；删掉某句说明后模型依然稳定写对的，永久删除。
