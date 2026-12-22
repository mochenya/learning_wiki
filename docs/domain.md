# 领域原语与规则（Domain）

[设计理念](philosophy.md) · [写入 Schema](upsert-session.schema.json) · [样例](examples/README.md)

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
| **Concept**（节点） | `id` | `domain`（少而稳的入口）与 `topic`（可跨会话复用的专题粒度）共用。避免为语法关键字或具体代码标识符（如 `i32`、`user.age`）建节点；同名异义不合并（如二叉堆与内存堆）。 |
| **SessionLink**（边） | `(session_id, concept_id)` | 写入侧体现为 `Session.concepts[]`（含 `note` 说明切入角度）。同一会话与同一概念只连一次；一般连最具体的 Topic，不连 AI 顺带提及的概念。 |
| **ConceptHierarchy**（边） | `(child_id, parent_id)` | 唯一概念间直接边 `part_of`，保存在子概念的 `parent_ids[]`，构成**多父级 DAG**。拒绝自环、环路和重复父级。 |

## 数据结构

### Session

写入字段、类型、枚举（`kind` / `status`）与字数预算以 [upsert-session.schema.json](upsert-session.schema.json) 为**唯一真源**。Schema 之外的领域约定：
- **服务端时间**：`created_at`、`updated_at` 仅存在于存储记录与读取结果，写入输入禁止指定。
- **来源（`source`）**：V1 每条记录保存单个外部会话（`provider` 必填，`url`、`session_id` 可选）。定位符仅用于用户本人回查，不代表服务端有权限拉取原文，也不应要求用户公开分享对话。

### Concept

参考 [concepts.json](examples/concepts.json)。专题正文可依据更可靠的资料持续修订，与保留历史经历的 Session 互补。

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | string | 稳定引用标识，改名时不变 |
| `title` | string | 可读名称 |
| `level` | `domain` \| `topic` | 区分一级领域与专题 |
| `aliases` | string[] | 同义名与常用英文，用于检索和防重 |
| `parent_ids` | string[] | 指向父级 Concept，根领域为空 |
| `summary` | string? | 一句话界定范围 |
| `body` | string? | Markdown 正文；跨会话出现有价值的综合时再写，重要结论附依据 |
| `updated_at` | datetime | 概念正文或元数据最近修订时间（新增反链通过查询体现） |

## 派生视图（非底层实体，全部由查询计算）

1. **概念反链时间线**：沿 `SessionLink` 按时间倒序展示历次学习及 `note`；查上级概念时沿父级去重聚合。
2. **概念横向共现网**：概念 A、B 的共现次数 = **直接关联**两者的不同 Session 数（不计父级展开与顺带提及）；点击共现边可溯源原记录。
3. **未解决疑惑账本**：默认只列 `unresolved` 和 `partial`；`unknown` 单独可查。
4. **日报 / 周报**：按学习日统计用 `started_at`（缺失单列“学习时间未知”）；按归档日统计用 `created_at`。

## 时间与疑惑生命周期

- **时间约定**：一律使用带时区的 ISO 8601（如 `2026-12-11T07:35:00+08:00`）。禁止用补录时刻代替 `started_at`；年份或时区不确定则省略；仅知时分且日期/时区可信时秒位补零。记录不设结束时间，也不从 `updated_at` 推算学习时长。
- **同场疑惑演进**：同一问题有新进展时复用原 `doubt.id`；`ref` 只能指向本场已存在的表达 ID。若后续追问证明问题重现，允许状态从 `resolved` 回退到 `partial`。
- **跨会话解决旧疑惑（编码待定）**：跨会话身份由 `(session_id, doubt_id)` 唯一确定，不能仅凭文本相似或局部 ID 相同合并。候选方案为限定标识（如 `s-stack-01/d2`），具体编码、补录顺序和状态优先级待实现该特性前定案。

## Session 增量更新不变量

- 缺失字段保持不变，不用 `null` 表示删除；按 ID 合并的数组传 `[]` 表示无新增，不隐含清空。
- `ai_covered_range`、`user_focus_range` 更新时整组替换。
- `user_expressions` 按 ID 追加去重，**禁止同 ID 静默覆盖旧陈述**（认识变化时保留旧条并新增 `revision`）。
- `doubts`、`concepts` 按 ID 替换命中元素，未命中元素保留；`ref` 必须指向本场已存在（含同次新增）的表达 ID。
- 仅含 `id` 或目标不存在的局部补丁应拒绝，避免产生残缺记录；重复提交相同补丁为幂等无变化。

## Agent 提取与诚实性约束

> **提取指令**：阅读可见对话，优先关注用户反复追问、主动复述、预测、质疑和纠正 AI 的片段。判断是续接已有学习主线还是另建记录，优先复用已有专题。用第一人称整理关键表达，补全指代但保持原意、确定程度与推理边界；严格区分 AI 的解释与用户表露的认识；无证据时留空数组或标 `unknown`；只填有依据的时间和来源。

**推荐提取顺序**：先判断主线归属 → 按讨论顺序写覆盖范围与关注点 → 摘取最能体现判断的少数表达 → 仅记录有依据的疑惑并复用表达 ID（避免在多处重复同一句话）→ 最后拟标题与概述并对照原文复核主语、条件与不确定词。

### 口语整理正反例

原话：*“他本身就是从Vec里面根据id取出只读引用啊”*（上下文为 `get_user` 为何不复制整个 `User`）。
- **合格整理**（展示时标明“我的表达（经整理）”）：`我认为 get_user 从 Vec<User> 中按 id 取得只读引用，所以不需要复制整个 User。`
- **不合格改写**：
  - `我掌握了 Rust 零拷贝与生命周期机制。`（夸大范围与能力）
  - `我知道可以修改 age。`（把 AI 后续结论冒充用户原有认识）
  - `我缺乏硬件基础。`（把用户的自我怀疑写成确定诊断）

### 关键边界判断

- **`kind` 无高低顺序**：允许推理（`reasoning`）得出错误结论；用户指出 AI 举例偏题属于 `challenge`，不是 `revision`（修正自己）。
- **疑惑留空与状态克制**：普通提问不等于困惑，无卡点写 `doubts: []`。AI 表扬、用户沉默、换话题或点击保存都不能证明 `resolved`；AI 已给出回答但尚未看到用户反馈时标 `unknown`，且 `resolution` 应写清谁做了什么（如“AI 解释了……”），不要替用户宣称“已明白”。
