# Web API v1 契约与鉴权设计

[CLI 与 MCP 接口](api.md) · [OpenAPI 3.1 规范](openapi.json) · [后端指南](agents/backend.md) · [使用与部署](usage.md)

> Web API v1 基于 **Gin + Huma v2（`humagin`）** 构建，是与 CLI、MCP 平级的第三个入口。本页作为路由、权限与安全边界的人类速查目录；完整请求/响应模型与字段校验范围以 [OpenAPI 3.1 规范](openapi.json) 与交互式 `/docs` 为唯一真源。所有学习业务读写均复用 `internal/app`（或远程 `transport.Client`），写入校验复用 [Session Schema](upsert-session.schema.json) 与 [Concept Schema](upsert-concept.schema.json)，不改动 `learningwiki.db` 的结构与 `/mcp` 协议。

## 运行模式与安全边界

| 模式 | 启动入口 | 登录方式 | 独立状态库 `web.db` | 本机配置管理 `/api/v1/local/*` |
|---|---|---|---|---|
| **本机回环模式** | `learningwiki web`（默认 `127.0.0.1:8766`） | 启动时签发 60 秒一次性 `code`，访问 `/auth/local?code=...` 自动换取 Cookie，无需预先配置 `LEARNINGWIKI_TOKEN` | 默认与 `learningwiki.db` 同目录 | **仅本机回环注册** |
| **常驻 / 公网反代模式** | `learningwiki mcp http` 且 `[web] enabled = true` | `POST /api/v1/auth/login` 验证 `LEARNINGWIKI_TOKEN` 换取 Cookie（可热开启匿名只读） | 默认与 `learningwiki.db` 同目录 | **不注册（404）** |

核心边界：
- **独立运行态库 `web.db`**：存储有状态会话（`web_sessions`）、热更新站点设置（`web_settings`）、MCP OAuth 覆盖（`oauth_settings`）、安全审计（`auth_events`）、访问记录（`web_access_logs`）与脱敏 MCP 工具调用记录（`mcp_tool_calls`），权限 `0600`、WAL 模式。与 `learningwiki.db` 完全分离，避免与 MCP 写入争抢写锁，也不会混入 `learningwiki backup` 备份。
- **不影响 `/mcp`**：开启匿名访问仅放行 Web 只读 `GET` 接口，`/mcp` 与 `/.well-known/*` 始终保持原有强制鉴权。
- **跨模式会话隔离**：本机 `/auth/local` 签出的会话指纹为 `local`，公网常驻模式拒绝接受；公网登录会话绑定主 `LEARNINGWIKI_TOKEN` 的不可逆短指纹，更换主密钥后旧会话自动失效。

## 鉴权、Cookie 与匿名只读矩阵

Web 端使用**有状态 Session + `HttpOnly` Cookie（`lw_session`）**：
- 数据库只存随机 32 字节会话 Token 的 `SHA-256` 摘要（`token_hash`），对外设备管理使用独立短 ID（`ws_...`）。
- Cookie 属性固定 `HttpOnly=true`、`SameSite=Lax`、`Path=/`；HTTPS 或配置 `https://` `server.public_url` 时强制 `Secure=true`，纯回环 HTTP 自动降为 `false`。
- 写请求（`POST`/`PUT`/`PATCH`/`DELETE`）校验同源 `Origin`/`Host`（缺失 `Origin` 时额外检查 `Sec-Fetch-Site`），有 JSON 请求体的接口强制要求 `Content-Type: application/json`（非法类型返回 `415`）并由 Huma `MaxBodyBytes` 限制请求体大小（超限返回 `413`）。
- 路由按权限分组挂载 Huma 组级中间件（公开 / 只读 / 写入 / 管理员 / 仅本机），全局挂载 Gin panic recovery（异常统一返回 `500 INTERNAL_ERROR` JSON）与标准库 `log/slog` 结构化日志（仅写 `stderr`，附 `X-Request-Id` 与耗时，严禁输出 Token、Cookie 或学习正文）。

| `web_settings.allow_anonymous` | 未登录（匿名） | 管理员已登录 |
|---|---|---|
| **`false`（默认）** | 仅可访问 `GET /api/v1/meta`、`POST /api/v1/auth/login` 与 `/robots.txt`，其余返回 `401 UNAUTHORIZED` | 完整读写；本机模式额外可访问 `/api/v1/local/*` |
| **`true`（匿名只读）** | 放行只读 Wiki `GET` 接口（按 IP 限流）；`hide_source_locator=true` 时详情脱敏 `source.url` 与 `source.session_id`；写接口返回 `403 READ_ONLY` | 解锁全部写操作、完整 `source`、设备与设置管理 |

## 真实 IP 提取规则

`ClientIP` 严格受 `server.trusted_proxies` 白名单控制：
- **未配置 `trusted_proxies`（本机直连默认）**：无条件忽略 `X-Real-IP` / `X-Forwarded-For`，直接取 TCP 对端 `r.RemoteAddr`。
- **已配置 `trusted_proxies`（如 `["127.0.0.1/32", "::1/128"]`）**：仅当 `r.RemoteAddr` 落在白名单内时，优先读反代覆盖写入的 `X-Real-IP`，否则从右往左剥离可信代理后取 `X-Forwarded-For` 中第一个不可信 IP。

## 接口清单

### 1. 元信息与会话认证

| 方法与路径 | 权限 | 输入 / 参数 | 成功响应 |
|---|---|---|---|
| `GET /api/v1/meta` | 公开 | 无 | `200` `{authenticated, read_only, allow_anonymous, can_login, can_manage_config, can_manage_oauth, site_title, site_subtitle}`（登录后附带 `mode`、`version`） |
| `GET /auth/local` | 仅本机回环 | `?code=<60秒一次性码>` | `302 /` + `Set-Cookie: lw_session`（用完即毁，复用返回 `403`） |
| `POST /api/v1/auth/login` | 公开（5次/分/IP 限流） | `{"token":"lw_...","device_name?":"主力笔记本"}` | `200` `{"session_id":"ws_...","expires_at":"RFC3339"}` + `Set-Cookie`（`device_name` 留空由 UA 自动推导，原始 `user_agent` 独立只读留存） |
| `POST /api/v1/auth/logout` | 已登录 | 无 | `204`（服务端删行 + 下发 `Max-Age=-1` 清 Cookie） |
| `GET /api/v1/auth/sessions` | 管理员 | 无 | `200` `{"items":[{id, device_name, user_agent, created_ip, last_ip, created_at, last_seen_at, expires_at, current}]}` |
| `PATCH /api/v1/auth/sessions/{id}` | 管理员 | `{"device_name":"宿舍电脑"}` | `200` 返回更新后的设备会话（可修改当前本机或其他设备备注，不覆盖原始 `user_agent`） |
| `DELETE /api/v1/auth/sessions/{id}` | 管理员 | 路径参数 `id` | `204`（立即失效；若为当前设备同时清 Cookie） |
| `DELETE /api/v1/auth/sessions` | 管理员 | `?others=true`（必填） | `200` `{"revoked": N}` |

### 2. Wiki 业务数据（复用共享用例）

所有查询接口使用 `GET`，返回结构与 [CLI / MCP 契约](api.md) 一致；所有写入接口使用 `POST`，请求体与 [Session Schema](upsert-session.schema.json) / [Concept Schema](upsert-concept.schema.json) 完全同步。

| 方法与路径 | 权限 | 参数 / 请求体 | 底层用例与说明 |
|---|---|---|---|
| `GET /api/v1/context` | 只读 | `query`（必填）, `limit`, `provider`, `source_url`, `source_session_id` | `get_context` |
| `GET /api/v1/sessions` | 只读 | `query`, `concept_id`, `provider`, `source_url`, `source_session_id`, `from`, `to`, `limit`, `cursor` | `list_sessions`（`Page<SessionSummary>`） |
| `GET /api/v1/sessions/{id}` | 只读 | 路径参数 `id` | `get_session`（匿名且启用脱敏时隐藏 `source.url` 与 `source.session_id`） |
| `POST /api/v1/sessions` | 管理员 | Session JSON 对象；可选 `?dry_run=true`（仅本地有效） | `upsert_session` |
| `GET /api/v1/concepts` | 只读 | `query`, `parent_id`, `level`, `limit`, `cursor` | `find_concepts`（`Page<ConceptSummary>`） |
| `GET /api/v1/concept-tree` | 只读 | 无 | 服务端翻页聚合全部概念，返回 `{"items":[{id,title,level,parent_ids}]}` |
| `GET /api/v1/concepts/{id}` | 只读 | 路径参数 `id` | `get_concept` |
| `POST /api/v1/concepts` | 管理员 | Concept 批次 JSON 对象 | `upsert_concept` |
| `GET /api/v1/doubts` | 只读 | `concept_id`, 可重复 `status`, `limit`, `cursor` | `list_doubts`（`Page<DoubtSummary>`） |

### 3. Web 动态设置与审计日志（`web.db`）

| 方法与路径 | 权限 | 输入 / 参数 | 说明 |
|---|---|---|---|
| `GET /api/v1/web/settings` | 管理员 | 无 | 返回全部当前生效的 `web_settings` |
| `PATCH /api/v1/web/settings` | 管理员 | 局部 JSON 对象（拒绝未知键） | 白名单键：`allow_anonymous`、`hide_source_locator`、`robots_disallow`、`session_ttl_days`、`site_title`、`site_subtitle`、`access_log_enabled`、`access_log_retention_days`（取值范围见 OpenAPI） |
| `GET /api/v1/web/logs/access` | 管理员 | `actor`(`anonymous`/`admin`), `ip`, `limit`(1..100), `cursor` | 分页返回 API 访问记录（跳过静态资源、`/api/v1/meta` 及日志查询自身） |
| `GET /api/v1/web/logs/auth` | 管理员 | `event`, `ip`, `limit`(1..100), `cursor` | 分页返回安全审计事件（`login_ok`、`login_fail`、`logout`、`kick`、`settings_updated`） |
| `GET /api/v1/web/logs/mcp` | 管理员 | `tool`, `status`, `ip`, `limit`(1..100), `cursor` | 分页返回脱敏 MCP 工具调用记录，包含客户端、结果、耗时和写入动作，不包含工具参数或学习正文 |

#### MCP OAuth 管理

仅常驻服务的已登录管理员具有 `can_manage_oauth`。保存和恢复还需在 `X-Admin-Token` 请求头再次提供管理员访问密钥，反代和日志不得记录该请求头。

| 接口 | 输入 | 行为 |
|---|---|---|
| `GET /api/v1/web/oauth` | 无 | 返回整组配置、版本、来源、公开地址、静态令牌是否可用及公钥状态 |
| `POST /api/v1/web/oauth/test` | OAuth 配置 | 按启用状态测试草稿，不写入。连接失败返回 `200` 和 `ok=false`，按步骤给出结果 |
| `PUT /api/v1/web/oauth` | `{revision, config}` | 显式传入 `config.enabled`。整组覆盖，启用时先构建验签器 |
| `DELETE /api/v1/web/oauth` | `?revision=当前版本` | 清除覆盖并恢复进程启动时的文件配置 |

写入成功返回新快照并记录 `settings_updated`。保存和恢复都会递增版本，过期版本返回 `409`。测试、保存和恢复限流，超限返回 `429`。运行状态分为 `disabled`（已关闭）、`ready`（已加载）、`degraded`（刷新失败但有缓存）与 `unavailable`（没有可用签名公钥）。

### 4. 本机管理接口（仅 `learningwiki web` 回环模式注册）

| 方法与路径 | 权限 | 输入 / 输出 | 说明 |
|---|---|---|---|
| `GET /api/v1/local/config` | 管理员 | 输出 `{"path","config"}` | 返回配置文件路径与可编辑配置（不含明文 Token，未显式配置的 token_env 保持省略） |
| `PUT /api/v1/local/config` | 管理员 | `config.Config` JSON 对象 | 校验并原子写回 `config.toml`，返回 `restart_required: true` |
| `GET /api/v1/local/doctor` | 管理员 | 输出 `{"ok","mode","message"}` | 执行本机 SQLite 或远程连接诊断 |
| `POST /api/v1/local/backup` | 管理员 | 入参 `{"path":"..."}` | 仅 `mode = "local"` 可用，拒绝覆盖已有目标文件 |

### 5. OpenAPI 3.1、交互式文档与其他路由

- `GET /openapi.json`（及 `.yaml`、`openapi-3.0.json`）：由 Huma v2 从强类型 Go 结构体与内嵌 JSON Schema 自动生成 OpenAPI 3.1 规范；离线可通过 `make openapi` 导出到 [docs/openapi.json](openapi.json) 供前端 `openapi-typescript` 生成类型（单测自动校验同步防漂移）。
- `GET /docs`：内置 Scalar 交互式 API 调试页。
- **文档访问控制**：`/docs`、`/openapi*`、`/schemas/*` 仅在**本机回环模式**或**管理员登录后**可访问；公网未登录请求统一返回 `401 UNAUTHORIZED`。
- `GET /robots.txt`：按 `web_settings.robots_disallow` 返回 `Disallow: /` 或 `Allow: /`。
- `GET /`：默认提供通过 `internal/webui` 内嵌的 SPA 前端静态产物（`/assets/*` 带内容哈希返回 `immutable` 长期缓存，入口与 SPA 历史路由回退返回 `index.html` 且带 `Cache-Control: no-cache`）；纯 Go 构建未生成前端产物时自动回退至极简就绪占位页。

## 统一错误响应与状态码映射

Huma 错误工厂已覆写为与 CLI/MCP 一致的 `Problem` JSON 结构：

```json
{"code":"READ_ONLY","field":"","message":"当前为匿名只读模式，禁止写入","hint":"请输入密钥登录后再执行修改操作。"}
```

| HTTP 状态码 | 对应业务错误码 | 调用方建议处理 |
|---|---|---|
| `400`、`413`、`415`、`422` | `INVALID_INPUT`、`INVALID_REFERENCE` | 按 `field` 标红表单项并展示 `message`/`hint`（`422` 为 Huma 参数/结构校验失败，`413` 超体积上限，`415` 非 JSON） |
| `401` | `UNAUTHORIZED` | 未登录或会话已失效，引导进入登录页 |
| `403` | `READ_ONLY`、`FORBIDDEN` | 匿名只读拦截写操作，或 Origin/一次性码校验失败 |
| `404` | `SESSION_NOT_FOUND`、`CONCEPT_NOT_FOUND`、`NOT_FOUND` | 提示目标不存在并刷新列表 |
| `409` | `EXPRESSION_CONFLICT`、`CONCEPT_CONFLICT`、`CONCEPT_CYCLE` | 读取最新详情解决冲突或修正父级关系 |
| `429` | `RATE_LIMITED` | 读取 `Retry-After` 响应头，稍后重试 |
| `503` | `AUTH_NOT_CONFIGURED`、`SERVICE_UNAVAILABLE` | 未配置静态 Token 时提示配置；更新服务等子能力未启用时提示暂不可用 |
| `500` | `INTERNAL_ERROR` | 不暴露 SQL、路径或凭据；写入超时后先查结果再决定是否重试 |

## 版本与更新

以下接口均要求管理员会话。POST 成功返回 202 和状态快照，安装与检查在后台执行，客户端在任务运行期间每秒读取一次状态。

| 接口 | 行为 |
|---|---|
| GET `/api/v1/system/info` | 当前 Web 进程的构建信息，未注入构建时间时省略 `build_time` |
| GET `/api/v1/system/update` | 运行版本、已安装版本、可用版本、进度及安装和重启能力，不请求发布站点 |
| POST `/api/v1/system/update/check` | 检查最新稳定版，可选 `?auto=true` 复用 24 小时内的成功结果 |
| POST `/api/v1/system/update` | 提交 `{"expected_version":"0.3.0"}`，必须与上次检查及重新获取的最新稳定版一致 |
| POST `/api/v1/system/restart` | 仅独立回环 Web 在已安装新版本后受理，常驻服务返回 403 |

安装限脚本托管的发布版，常驻服务还需配置文件显式开启 `web.allow_self_update`。任务冲突或没有待重启版本时返回 409。重启受理后查询 `/api/v1/meta`，核对目标版本再刷新页面。检查结果和任务进度仅保存在当前进程中。
