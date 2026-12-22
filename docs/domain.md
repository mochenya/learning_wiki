# 领域原语与建模规范（Domain）

[设计理念](philosophy.md) · [开发规范](conventions.md) · [Session Schema](upsert-session.schema.json) · [Concept Schema](upsert-concept.schema.json) · [样例](examples/README.md)

## 核心原语：2 种节点 + 2 种边

```mermaid
flowchart BT
  S1["Session · Rust 所有权"] -->|SessionLink| T1["Topic · 所有权与借用"]
  S1 -->|SessionLink| T2["Topic · Rust 内存布局"]
  S2["Session · 栈与堆"] -->|SessionLink| T2
  S2 -->|SessionLink| T3["Topic · 栈与堆内存管理"]
  T1 -->|part_of| R["Domain · Rust"]
  T2 -->|part_of| R
  T2 -->|part_of| C["Domain · 计算机系统"]
  T3 -->|part_of| C
```

| 原语 | 标识 | 职责与边界 |
|---|---|---|
| **Session**（节点） | `id` | 按**连续学习主线**划分。一次外部对话偏题应拆成多条（可共用 `source`）；跨天连续追问同一问题保持一条并增量更新。保留用户当时的判断，即使事后被推翻也不改写历史。 |
| **Concept**（节点） | `id` | `domain`（少而稳的大领域入口）与 `topic`（可跨会话复用的专题粒度）共用。避免为语法关键字或具体代码标识符（如 `i32`、`user.age`）建节点；同名异义不合并（如二叉堆与内存堆）。 |
| **SessionLink**（边） | `(session_id, concept_id)` | 写入侧体现为 `Session.concepts[]`（含简短 `note` 说明切入角度）。同一会话与同一概念只连一次；一般连最具体的 Topic，不连 AI 顺带提及的概念。 |
| **ConceptHierarchy**（边） | `(child_id, parent_id)` | 唯一概念间直接边 `part_of`，保存在子概念的 `parent_ids[]`，构成**多父级 DAG**。拒绝自环、环路和重复父级。 |

## 建模方式与数据结构

### Session

采用结构扁平的 **JSON Object** 建模，便于一段问答结束后创建或局部更新。所有写入字段的类型、长度预算、固定枚举（`kind` / `status`）以及类似 Pydantic `Field(description=...)` 的写入说明，均以 [upsert-session.schema.json](upsert-session.schema.json) 为**唯一真源**，直接约束 MCP / Agent 产出简短、准确、低上下文负荷的记录。

Schema 之外的核心领域约定：
- **来源解耦（`source`）**：V1 每条记录保存单个外部会话（`provider` 必填）。网页版配 `url`（如 `chatgpt`），Agent 端配 `session_id`（如 `codex`）；未知定位符直接省略，不伪造占位链接，也不要求用户公开分享对话。
- **时间字段**：统一用带时区的详细 ISO 8601（如 `2026-12-11T07:35:00+08:00`）。只保留三个时间：Agent 填写已知的 `started_at`（年份或时区不确定则省略，禁止用补录时刻代替；仅知时分且日期/时区可信时秒位补零），服务端维护 `created_at` 与 `updated_at`（写入输入禁止指定）。**不设 `ended_at`**，也不从更新时间推算学习时长。

### Concept

写入字段与约束以 [upsert-concept.schema.json](upsert-concept.schema.json) 为唯一真源，参考 [concepts.json](examples/concepts.json)。专题正文可随跨会话积累与更可靠资料持续修订，与保留历史经历的 Session 互补。

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | string | 稳定可读 slug，改名时不变 |
| `title` | string | 可读名称 |
| `level` | `domain` \| `topic` | `domain` 为顶层大领域（`parent_ids` 必空）；`topic` 为下属专题（`parent_ids` 至少 1 个） |
| `aliases` | string[] | 同义名与常用英文，用于检索和防重 |
| `parent_ids` | string[] | 指向父级 Concept，动态计算层级（不存死数字 depth） |
| `summary` | string? | 一句话界定范围 |
| `body` | string? | Markdown 正文；跨会话出现有价值的综合时再写，重要结论附依据 |
| `created_at`、`updated_at` | datetime | 服务端维护的创建与最近修订时间（新增反链通过查询体现） |

### 联合创建与读取

- 新建 Session 时省略 Wiki ID，提供标题、来源、概述、两组范围、表达、疑惑及直接关联。表达和疑惑可为空。起始时间只填已知值。传入 ID 始终要求目标已存在。
- 创建和续写都可用 `new_concepts` 声明缺失节点，父子可同批、顺序任意。按整批最终关系检查父级和环路。声明不建立会话关联，只有 `concepts` 产生直接边，参见 [Pod 联合创建](examples/pod.create.json)。
- 同批重复声明 ID 拒绝。与库中同 ID 的声明仅比较显式提供的内容，父级和别名按集合比较。一致则复用，冲突则拒绝全次提交。已有专题编辑和正文维护走独立 `upsert_concept`。概念、会话、边与检索索引同一事务提交或回滚。
- [概览](examples/rust.context.json)分开呈现 AI 覆盖、用户关注和少量原有表达，保留表达的发生顺序。疑惑数量由状态计算，零条待解决不代表全部已解决。[详情](examples/rust.detail.json)保留完整事实和标识。概览与详情均不保存请求中的概念声明。

### 派生视图（非底层实体，按需查询计算）

- **概念反链时间线**：沿 `SessionLink` 按时间倒序展示历次学习及 `note`；查上级概念时沿父级去重聚合。
- **概念横向共现**：概念 A、B 的共现次数 = **直接关联**两者的不同 Session 数（不计父级展开与顺带提及）；点击可溯源原记录。
- **疑惑查询**：默认关注 `unresolved` 和 `partial`；`unknown` 单独可查。

## Session 局部更新与疑惑演进不变量

- **局部更新语义**：缺失字段保持不变，禁止用 `null` 表示删除；按 ID 合并的数组传 `[]` 表示无新增，不隐含清空；仅含 `id` 或目标不存在的补丁应拒绝；重复提交相同补丁为幂等无变化。
- **字段合并策略**：`ai_covered_range`、`user_focus_range` 整组替换；`doubts`、`concepts` 按 ID 替换命中元素、保留未命中元素；`user_expressions` 按 ID 追加去重，**禁止同 ID 静默覆盖旧陈述**（认识改变时保留旧条并新增 `revision`）。
- **疑惑引用与状态演化**：同场继续讨论同一问题时复用原 `doubt.id`；`ref` 必须指向本场已存在（含同次新增）的表达 ID，避免重复写同一段推理。若后续表达表明问题重现，允许状态从 `resolved` 回退到 `partial`。跨会话区分疑惑的逻辑身份为 `(session_id, doubt_id)`（具体跨会话引用语法待实现时再定）。

## Agent 提取与口语整理预期

> **写入指引**：重点观察用户反复追问、主动复述、预测、质疑和纠正 AI 的位置。先判断是续接已有学习主线还是另建记录，再按顺序写覆盖范围与局部关注点，摘取少数关键表达与有依据的疑惑（复用表达 ID，避免多处重复），最后补标题与概述并对照原文复核主语、条件与不确定词。

### 口语整理正反例

原话：*“他本身就是从Vec里面根据id取出只读引用啊”*（上下文为 `get_user` 为何不复制整个 `User`）。
- **合格整理**（消除脱离上下文的理解负荷，展示时标明“我的表达（经整理）”）：
  `我认为 get_user 从 Vec<User> 中按 id 取得只读引用，所以不需要复制整个 User。`
- **不合格改写**：
  - `我掌握了 Rust 零拷贝与生命周期机制。`（夸大范围与掌握程度）
  - `我知道可以修改 age。`（把 AI 后续结论冒充用户原有认识）
  - `我缺乏硬件基础。`（把用户的自我怀疑写成确定诊断）

### 易混边界

- **`kind` 无高低顺序**：允许 `reasoning` 推出错误结论；用户指出 AI 举例偏题是 `challenge`，不是 `revision`（修正自己）。
- **疑惑宁缺毋滥**：普通提问不等于困惑，无卡点写 `doubts: []`。AI 表扬、沉默、换话题或保存动作都不能证明 `resolved`；AI 已作答但未见用户反馈时标 `unknown`，`resolution` 须写明谁做了什么（如“AI 解释了……”），不替用户宣称“已明白”。
