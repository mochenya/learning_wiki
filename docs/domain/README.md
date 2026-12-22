# 领域模型

[设计入口](../README.md) · [写入 Schema](upsert-session.schema.json) · [写作规范](writing.md) · [完整案例](../examples/README.md)

## 两个节点、两种边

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

Session 按**连续的学习问题**划分。一次对话从所有权的动机走到字段借用，有连贯的推理线索，保持一条记录。突然转到 Docker 安装时另建一条，两条可以共用来源。后来在 Codex 开始另一场实践，创建新记录，复用原有专题。跨天本身不触发切分。

Concept 由领域和专题共用。Domain 是少而稳的检索入口，Topic 是能容纳多次学习的专题。优先复用相同含义的名称和别名。`Rust 所有权与借用` 适合建专题，`user.age` 留在具体案例。只在含义明确时合并同名概念，例如二叉堆和动态内存分配中的堆要区分。

| 关系 | 逻辑标识 | 在记录中的表示 |
|---|---|---|
| SessionLink | `(session_id, concept_id)` | Session 的 `concepts[]`，元素为 `{id, note?}`。`id` 指向 Concept，`note` 说明这场学习如何涉及该专题。 |
| ConceptHierarchy | `(child_id, parent_id)` | 子 Concept 的 `parent_ids[]`。允许多个父级和更深的专题层级。拒绝自环、环路和重复父级。 |

同一 Session 与同一概念只关联一次。一般连最具体的 Topic，尚未细分时可直接连 Domain。查询上级时沿父级去重聚合。概念 A、B 的共现次数是直接关联两者的不同 Session 数，点击应能回到这些记录。避免把 AI 顺带提到的概念、自动展开的父级计入共现。

## Session 与三个内嵌对象

[输入契约](upsert-session.schema.json) 提供逐字段 description。[Rust 示例](../examples/rust.create.json) 是创建请求，存储时由服务端补齐记录元数据。下表中的 `?` 表示字段可省略，未知内容直接省略，空集合传 `[]`。

| 字段 | 类型 | 语义 |
|---|---|---|
| `id` | string | 稳定 Wiki 标识，区分同一外部会话中的多个学习主题。首次写入可由服务端生成，更新必传。 |
| `title` | string | 检索列表中的具体主题，不写掌握程度。 |
| `started_at` | datetime? | 原始学习主线的已知起点。 |
| `source` | SourceRef | `provider` 为小写平台名，`url?` 和 `session_id?` 定位外部会话。只知道平台时允许仅保留平台，此时无法直接回查。 |
| `recap` | string | 一两句描述起点、过程、落点。 |
| `ai_covered_range` | string[] | AI 实质展开的知识范围，按讨论顺序排列。 |
| `user_focus_range` | string[] | 从用户行为归纳的局部关注点。 |
| `user_expressions` | UserExpression[] | `{id, kind, statement}`。ID 在本条 Session 中稳定。每段一个行为类型和一条整理过的第一人称表述。 |
| `doubts` | DoubtItem[] | `{id, point, status, ref?, resolution?}`。问题、解决状态、可选的本地表达引用与一句反馈。 |
| `concepts` | ConceptLink[] | SessionLink 在写入侧的表示，按 Concept ID 关联。 |
| `created_at`、`updated_at` | datetime | 服务端维护的首次归档与最近一次有效修改时间，只出现在存储记录和读取结果中。 |

**时间约定。** 使用带时区的 ISO 8601 时间戳，如 `2026-12-11T07:35:00+08:00` 或 `2026-12-10T23:35:00Z`。不可把补录时刻当成学习时间。来源只展示时分时，可在日期和时区可信时将秒位补零表示分钟边界。信息不足则省略。记录可持续追加，不记录结束时间，也不从更新时间计算学习时长。按学习日查询时用 `started_at`，缺失时单列“学习时间未知”。按归档日查询使用 `created_at`。

**来源示意。** `{"provider":"chatgpt","url":"https://chatgpt.com/c/example"}` 和 `{"provider":"codex","session_id":"example-thread"}` 仅用于展示形状。定位符不能证明服务端有权限或能力取得原文。不要为补齐字段要求用户公开分享对话。

## Concept

[概念目录样例](../examples/concepts.json) 可供其余案例复用。

| 字段 | 类型 | 语义 |
|---|---|---|
| `id` | string | 引用用的稳定标识，改名时不变。 |
| `title` | string | 人可读名称。 |
| `level` | `domain` 或 `topic` | 区分领域与专题。 |
| `aliases` | string[] | 同义名称或常用英文，供检索和去重。 |
| `parent_ids` | string[] | 从子指向父，根领域为空。 |
| `summary` | string? | 一句话说明知识范围。 |
| `body` | string? | Markdown 知识正文。跨会话出现有价值的综合时再写，重要技术结论附来源。 |
| `updated_at` | datetime | 概念内容或元数据最近修订时间。新增反链通过查询体现。 |

专题正文可以被更可靠的资料修正。原 Session 保留用户当时的预测，即使结论后来被推翻。学习历程、历史误判、最近案例、疑惑和周报从 Session 查询生成。讨论频率仅表示活跃程度。

## 疑惑的历史与当前状态

同场继续追问，更新同一个疑惑 ID。`ref` 只能指向本场存在的表达，不能跨会话借用 `e1`。状态允许从“已解决”回到“部分解决”，前提是后续表达确实重新提出了同一个问题。

另一场学习解决旧疑惑时，应保留两次学习的证据。跨会话身份由原始 `(session_id, doubt_id)` 唯一确定，不能仅凭文本相似或局部 ID 相同合并。**编码仍待定**。候选方案是在后续条目的 `id` 中引用限定标识，例如 `s-stack-01/d2`；当前 Schema 只约束字符串形状，不会自动完成归并。首次实现该功能前需明确显式关联、补录顺序与同一问题的状态选择。

已建立可靠关联时，按有依据的学习先后顺序取最近状态，缺乏顺序依据时保留两条情况待确认。旧卡和后续证据都能回查。无论是否关联，疑惑账本默认只列 `partial` 和 `unresolved`；`unknown` 可单独查询。
