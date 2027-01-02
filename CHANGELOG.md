# 更新日志

按 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 组织，版本规则见[发版与依赖维护](docs/agents/release.md#版本号与标签规则)。

## [Unreleased]

## [0.3.0] - 2027-01-02

### 新增

- Web 设置新增「关于与更新」，可查看构建信息、检查并安装稳定版更新。本机独立 Web 可在更新后立即重启并自动刷新页面。
- 新增 MCP 工具调用审计日志（`GET /api/v1/web/logs/mcp` 与审计页 MCP 调用视图），仅记录工具名、客户端、耗时与写入动作等脱敏元数据，不保存参数与学习正文。`web.db` 升级至版本 4（启用 Web 时自动迁移，无需停机；升级前建议单独备份 `web.db`，演练恢复请另选目录）。
- 新增 Docker 独立容器部署支持（`Dockerfile`、`compose.yaml`、`.env.example` 与启动脚本）及环境变量覆盖（`LEARNINGWIKI_LISTEN`、`LEARNINGWIKI_PUBLIC_URL`、`LEARNINGWIKI_TRUSTED_PROXIES`、`LEARNINGWIKI_WEB_ENABLED`）。

### 变更

- `learningwiki web` 默认监听 `127.0.0.1:8766`。需要随机端口时使用 `--listen 127.0.0.1:0`。
- 允许在容器或反向代理前置场景下配置非回环 HTTP 监听，`learningwiki init` 兼容只读配置文件。

### 修复

- 修复 `web.db` 跨版本升级时的迁移标志表校验。
- 修复更新服务未启用时 HTTP 503 误报 `AUTH_NOT_CONFIGURED` 的问题，统一返回 `SERVICE_UNAVAILABLE`。
- 修复 TLS 请求下 `Origin` 同源校验降级放行与 `session list --to` 帮助文案被覆盖的问题，避免 `config.Save` 修改调用方切片。
- 修复前端知识图谱拖拽与力导向布局耦合以及设置表单重载丢失反馈提示的问题。

## [0.2.0] - 2026-12-26

### 修复

- 本机 Web 保存纯 OAuth 配置时保留省略的静态凭据来源，避免重启时意外要求 Token。
- MCP 工具 `get_context` 的 `limit` 上限与实际行为统一为 10。远程预览返回结构化 `INVALID_INPUT` 错误。
- 开发版 Web 的概念树接口改为 `GET /api/v1/concept-tree`。原路径 `/api/v1/concepts/tree` 现在读取 ID 为 `tree` 的概念详情，使用开发版的调用方需同步更新。
- 站点设置在同一写事务内读取并更新，避免并发提交相同设置时生成重复的变更摘要。
- CLI 向文件或管道输出失败时返回错误，避免将不完整的输出报告为成功。

### 变更

- 学习库与 Web 状态库打开时校验各自的标志表与迁移顺序，拒绝混用路径。此项校验本身不改变表结构。
- 会话与疑惑列表按上页末项续读，兼容旧版游标。分页时分批加载正文，概念详情直接从关联表统计会话数和共现次数。

### 安全

- 升级 `golang.org/x/net` 至 `v0.64.0`，修复 [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051)，同步升级 `golang.org/x/crypto` 至 `v0.60.0`。

### 新增

- 常驻 Web 管理员可测试和热更新 MCP OAuth、查看公钥状态、恢复文件默认值。`web.db` 升级至版本 3，常驻服务关闭 Web 后仍读取覆盖。升级前请[单独备份状态库](docs/usage.md#在-web-中管理-mcp-oauth)。

- 新增基于 Gin + Huma v2 的 Web API v1（`/api/v1/*`）、自动生成的 OpenAPI 3.1（`/openapi.json`、`docs/openapi.json`）与 Scalar 调试页（`/docs`）、标准库 `log/slog` 结构化日志、独立运行态库 `web.db`（有状态会话与设备管理、热更新站点设置、匿名只读开关与来源脱敏、受信任反代真实 IP 审计与访问日志），新增本机 `learningwiki web` 命令并支持在 `learningwiki mcp http` 中按 `[web] enabled = true` 共端口挂载。
- 新增内嵌单二进制的 Web 前端界面（`web/`：pnpm + Vite + React 19 + TypeScript + Tailwind CSS v4 + TanStack Query/Router + Oxlint/Oxfmt）：提供图版封面登录页（支持密钥登录、设备备注与受控匿名只读入口）、纯左侧导航栏、可交互多父级知识图谱与右侧详情抽屉、学习记录四层详情、疑惑追踪、全局 `⌘K` 搜索、独立安全审计与访问日志页，以及分类站点/设备/本机配置与运维设置页。

## [0.1.2] - 2026-12-22

### 新增

- HTTP MCP 支持作为 OAuth 2.1 资源服务器（RS）接入外部 IdP（适配 ChatGPT / Gemini 网页版）：提供 RFC 9728 元数据发现端点、JWKS 非对称 JWT 验签、`aud` 资源绑定校验与单人 `allowed_subjects` 白名单，并兼容静态 Token 双轨鉴权。

## [0.1.1] - 2026-12-22

### 新增

- Linux、macOS 和 Windows 可用安装脚本安装发布包，通过 `learningwiki update` 检查或升级版本。
- v0.1.0 用户首次升级时请先移走旧程序或另选安装目录，按[安装指南](docs/usage.md)安装新版。

## [0.1.0] - 2026-12-22

### 新增

- 通过本地 CLI、stdio 或 HTTP MCP 检索和维护学习会话与概念，支持远程 CLI。
- 支持 SQLite 本地存储、全文检索、诊断和备份。
- 提供 Make 构建、安装和本地发布命令。可用 `--version` 快速查询版本，用 `version --verbose` 查看构建信息。

### 变更

- CLI 和 MCP 统一报告构建版本，取消固定的 `0.1.0-dev`。原有 `version --json` 仍返回字符串。
