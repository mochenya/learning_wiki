# Learning Wiki · Agent Guide

Learning Wiki 是面向持续学习的个人知识外脑：Go 单二进制内嵌 React SPA，通过 CLI、MCP 和 Web API v1 共享同一套核心用例。

## 架构与边界

```text
cmd/learningwiki/     组装依赖、进程退出
internal/
  domain/             纯 Go 合并、引用与多父级 DAG 校验（不依赖 SDK 或 SQL）
  app/                共享用例、app.Caller 契约、检索排序与事务边界
  sqlite/             学习库（learningwiki.db）读写、FTS5 trigram 与时间线查询
  webstate/           独立 Web 运行态库（web.db：会话、动态设置、OAuth 覆盖、审计与日志）
  dbutil/             两库共用的 SQLite 连接配置、标志表校验与事务迁移
  cli/                Cobra 命令与终端展示（业务命令支持 --json）
  transport/          官方 Go SDK，stdio、HTTP 与远程 MCP 客户端
  web/                Gin + Huma v2 Web API v1、OpenAPI 3.1、鉴权与 SPA 路由
  webui/              go:embed 内嵌前端产物（无前端产物时返回 nil 回退占位页）
  config/             TOML、XDG 路径、凭据来源与原子配置写回
  logging/            log/slog 构造、ctx request_id 注入与脱敏
  httpx/              HTTP 启停、受信任反代真实 IP 与请求 ID
  audit/              跨传输层脱敏 MCP 调用审计事件接口
  buildinfo/          ldflags 注入的版本、提交与构建时间
  lifecycle/          服务优雅关闭与本机重启协调
  update/             官方发布包校验、下载与原子替换（不接触配置与数据库）
web/                  React SPA 前端工程，见 web/AGENTS.md
```

- 本地 `app.Service` 与远程 `transport.Client` 共用 `app.Caller`；入口层只处理参数、协议、鉴权和展示，远程模式绝不接触本地库或回退。
- `learningwiki.db` 与 `web.db` 物理分离：不得修改学习库表结构存 Web 状态，`learningwiki backup` 不含 `web.db`。
- 写入必须从原始 JSON 校验，严格区分缺省、`[]` 和 `null`；数据库事务内禁止网络请求。

## 核心红线

- **四层事实与语义保真**：AI 覆盖、用户关注、用户表达、疑惑严格分开；表达保留原观点、错误与不确定语气，禁止推断掌握度；表达按 ID 只追加不覆写（修正新增 `revision`）；不设 `ended_at`，不引入向量服务。
- **写入 Schema 真源**：写入字段、枚举与英文短说明保持 Go、[Session Schema](docs/upsert-session.schema.json)、[Concept Schema](docs/upsert-concept.schema.json) 与[样例](docs/examples/README.md)同步；机械规则由代码校验。
- **Web API 真源**：变更 Web 契约后必须运行 `make openapi` 与 `make web-api`（禁止手改 `web/src/api/schema.d.ts`），并保持 `make contract-check` 通过。
- **安全与禁区**：日志仅写 `stderr`，不得污染 `stdout` 机器输出或泄露凭据、Cookie、学习正文；禁止对个人库做写入测试；不修改或提交根目录历史草稿 `session-wiki-prototype.md`。
- **注释与提交**：Go 导出符号按 Go Doc 写简洁中文注释；提交遵循 Conventional Commits（如 `feat(session): 支持联合创建概念`）。

## 常用命令

除前端单独调试外均在仓库根目录运行；纯 Go 开发与 `go test ./...` 不依赖 Node。

- `go test ./internal/<pkg>` — 日常单包验证
- `make check` — Go 合并前必跑（格式、模块、`golangci-lint`、`go vet`、竞态）
- `make openapi && make web-api && make contract-check` — 写入或 Web 契约变更后必跑（需前端依赖）
- `make web-check` — 前端改动提交前必跑；跨端/鉴权/启停冒烟跑 `make web-e2e`
- `make build-all` — 构建内嵌完整前端的单二进制（纯 Go 占位页用 `make build`）

## 文档同步触发

代码改动影响已有文档事实时，主动检查并更新对应文档，不留过时描述：

| 改动范围 | 需检查并同步的文档 |
|---|---|
| 顶层目录、模块职责、常用命令或红线 | `AGENTS.md`、[web/AGENTS.md](web/AGENTS.md) |
| 产品边界、四层事实定义或反目标 | [docs/philosophy.md](docs/philosophy.md) |
| 领域规则、合并/引用/DAG 不变量、写入字段或枚举 | `docs/upsert-*.schema.json`、[docs/domain.md](docs/domain.md)、[docs/examples/](docs/examples/README.md) |
| CLI/MCP 工具、参数、排序分页或错误码 | [docs/api.md](docs/api.md)；影响外部 Agent 用法时同步 [skills/learningwiki/SKILL.md](skills/learningwiki/SKILL.md) |
| Web API 路由、鉴权、设置、OAuth 或自更新 | `make openapi`、`make web-api`、[docs/web-api.md](docs/web-api.md) |
| 安装、配置项、部署、自更新或备份恢复 | [docs/usage.md](docs/usage.md)、[docs/config.example.toml](docs/config.example.toml) |
| 验证矩阵、迁移规范或发版流程 | [docs/agents/backend.md](docs/agents/backend.md)、[docs/agents/release.md](docs/agents/release.md) |

## 按任务延伸阅读

不要预先通读全部文档，按当前任务按需查阅：

- 后端验证矩阵、用例扩展、MCP/Huma 契约细则与 SQLite 迁移：[docs/agents/backend.md](docs/agents/backend.md)
- 前端工程、视觉令牌与联调：[web/AGENTS.md](web/AGENTS.md)
- 领域模型、局部更新合并语义与口语提取规范：[docs/domain.md](docs/domain.md)
- CLI / MCP 接口契约、排序分页与错误码：[docs/api.md](docs/api.md)
- 发版步骤、版本规则与依赖维护：[docs/agents/release.md](docs/agents/release.md)
- 面向人类的设计理念与运维/速查文档（仅产品决策或同步更新时查阅）：[理念](docs/philosophy.md)、[Web API 速查](docs/web-api.md)、[使用与部署](docs/usage.md)
