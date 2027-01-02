# 使用与部署

[接口契约](api.md) · [Web API v1](web-api.md) · [Agent 技能](../skills/learningwiki/SKILL.md)

## Linux 和 macOS 安装

支持 amd64 和 arm64。先下载[安装脚本](../scripts/install.sh)，检查后执行。需要 sh、curl、tar、awk 和 sha256sum 或 shasum，无需 Go 或管理员权限。

```bash
curl -fsSL https://raw.githubusercontent.com/mochenya/learning_wiki/main/scripts/install.sh -o install.sh
sh install.sh
"$HOME/.local/bin/learningwiki" --version
```

默认从 GitHub Releases 安装最新稳定版，不覆盖已有程序，不修改 shell 配置。若 PATH 缺少安装目录，在 shell 配置中加入 `export PATH="$HOME/.local/bin:$PATH"`。首次使用本地库运行 `learningwiki init`，远程模式无需初始化。

用 `LEARNINGWIKI_INSTALL_DIR="$HOME/bin" LEARNINGWIKI_VERSION=0.1.0 sh install.sh` 可指定绝对目录和版本。旧版 v0.1.0 尚无自更新命令。切换到支持更新的发布版时，先移走旧程序或另选目录安装，使用 `command -v learningwiki` 确认可执行文件路径。

## Windows 安装

支持 x64 和 ARM64，使用 Windows PowerShell 5.1 或 PowerShell 7。可从仓库运行[安装脚本](../scripts/install.ps1)，也可下载后先检查脚本内容，再按本机的脚本执行策略运行。

```powershell
Invoke-WebRequest -UseBasicParsing -Uri https://raw.githubusercontent.com/mochenya/learning_wiki/main/scripts/install.ps1 -OutFile install.ps1
.\install.ps1
& "$env:LOCALAPPDATA\LearningWiki\bin\learningwiki.exe" --version
```

默认安装最新稳定版，可用 `.\install.ps1 -Version 0.1.0 -InstallDir "$HOME\bin"` 指定版本和目录。脚本不会修改 PATH 或覆盖同名文件。可把安装目录加入用户 PATH，重新打开终端后用 `Get-Command learningwiki` 确认路径。v0.1.0 没有更新命令，首次切换时需先移走旧程序或另选目录安装。

## CLI 自更新

以下命令适用于 Linux、macOS 和 Windows。

| 命令 | 行为 |
|---|---|
| `learningwiki update --check` | 只读取发布清单，不下载程序 |
| `learningwiki update` | 升级到最新稳定版，当前版本相同或更高时不改动 |
| `learningwiki update --to 0.1.1` | 指定已发布版本，可带 v 前缀，候选版需显式指定如 `0.1.1-rc.1` |
| `learningwiki update --check --json` | 输出操作前的 current、目标 target、是否存在更高版本 available、本次是否完成更新 updated。开发版另有 development=true，不参与版本比较 |

自更新仅替换由脚本安装、同目录 `.learningwiki-install` 记录路径匹配的程序。源码构建和其他安装方式请按原方式升级。安装和更新会核对同一 Release 的 SHA256 清单并试运行新程序。校验和能发现文件损坏，无法独立验证发布者身份。

涉及数据升级时，请先阅读[备份与恢复](#数据库备份升级与恢复)。更新成功后请重启正在运行的 Web 和 MCP 服务。更新命令不读取个人配置或数据库，不提供版本回滚或降级。其他命令不会自动检查版本。

Windows 建议先关闭使用同一程序的 MCP 服务。若无法直接替换运行中的文件，更新器会先把旧程序移到同目录的 `.learningwiki-new-*.exe.old`，再放入新程序。第二步失败时尝试恢复旧文件。若中途断电导致正式路径缺失，可在确认来源后把对应旧文件改回 `learningwiki.exe`。成功后若旧文件仍被占用，后台 PowerShell 会重试清理约 30 秒，仍被占用时可能留下临时文件。

## 从源码构建

在仓库根目录用 Go 1.27.5 或更高版本构建（如需内嵌完整 Web 前端，还需 Node.js 24+ 与 pnpm）。推荐使用 GNU Make 和 POSIX shell，安装了 Git 时会自动写入版本信息。首次运行 `init` 会创建配置和空库，已有配置为 remote 时无需初始化。

```bash
# 仅构建纯 Go 二进制（Web 入口回退占位页）
make build
# 构建前端并生成内嵌完整 Web UI 的单二进制
pnpm --dir web install --frozen-lockfile
make build-all
./bin/learningwiki version --verbose
./bin/learningwiki init
./bin/learningwiki doctor
```

没有 Make 时可运行 `go build -o ./bin/learningwiki ./cmd/learningwiki`，Windows 输出文件用 `./bin/learningwiki.exe`。直接构建的版本为 `dev`，提交显示为 `unknown`。

`make install` 会编译并覆盖安装到 `~/.local/bin`，可用 `make install BINDIR=/path/to/bin` 指定目录。下文假设该目录已加入 PATH，也可直接用 `./bin/learningwiki`。

| 命令 | 输出 |
|---|---|
| `learningwiki --version` | 程序名和版本 |
| `learningwiki version` | 仅版本，加 `--json` 返回 JSON 字符串 |
| `learningwiki version --verbose` | 版本、提交、Go 版本和目标平台，加 `--json` 返回含 `version`、`commit`、`go_version`、`os`、`arch` 的对象，构建时注入时间后另含 `build_time` |

版本查询无需配置或数据库。版本末尾的 `-dirty` 表示构建时工作区有未提交的变化。详见[发版与依赖维护](agents/release.md#版本号与标签规则)。

## 一次学习通常只要一次读、一次写

假设用户问「借用了 user.name，为什么调用一个需要 &mut self 的方法可能冲突？」

**开始学习。** 调用 `get_context`，传当前问题和能可靠取得的外部会话定位符。

```json
{
  "query": "Rust 结构体字段借用 user.name 和 user.age",
  "source": {"provider": "codex", "session_id": "example-thread"},
  "limit": 1
}
```

读[概览示例](examples/rust.context.json)。其中 AI 讲过所有权，用户关注字段级检查，用户曾预测修改 age 也会影响整个结构体。可以顺着这个预测比较「直接访问字段」与「调用方法」的借用范围。别把 AI 讲过的内容写成用户已接受的结论。`open_doubts=0` 仍可能有未反馈的解释。需要核对时用 `get_session` 查看[详情](examples/rust.detail.json)。

**连续追问。** 复用刚取得的概念与记录。同一主题无需每轮检索。话题明显改变时再检索。`source_sessions` 只说明来源相同，是否续接取决于问题主线。

**讨论收尾。** 先给简短预览，说明要新建还是续写、用户实际表达了什么、哪些地方仍不确定。按用户授权保存。无新增内容就跳过。预取的概念够用时，直接调用 `upsert_session`。缺少专题时在同一请求声明，见[完整 Pod 请求](examples/pod.create.json)。返回 ID 后留作本次续聊定位。

## MCP 常见路径

| 用户意图 | 推荐调用顺序 |
|---|---|
| 开始学习，结束时新建 | `get_context` → 讨论 → `upsert_session`。全新领域也可在最后一步一起创建 |
| 中途临时要求记录 | 先复用已有上下文。缺目录时 `find_concepts`，可能续聊时按来源 `list_sessions`，只补缺失信息 |
| 续接昨天的同一问题 | 定位候选 → `get_session` 看完整数组和 ID → `upsert_session` 只交变更。已有最新详情时复用 |
| 查看未解决的疑惑 | `list_doubts`，要看 AI 已答但没有反馈的记录，另传 `{"status":["unknown"]}` |
| 回顾本周学习 | `list_sessions` 指定时间和领域，按需翻页，重点看用户如何推理和改变看法 |
| 整理长期专题 | `get_concept` → `list_sessions` → 按需取详情 → 经授权 `upsert_concept`，综合结论附来源 |

如果 `concepts_truncated=true`，目录没出现某个词不能证明概念不存在。用别名搜索后再新建。来源、时间或引用 ID 不确定时，不编造占位值。

## 用 CLI 浏览

以下命令默认面向人阅读。为脚本或 Agent 加 `--json`。本地和远程模式使用同样的业务命令。

```bash
learningwiki doctor
learningwiki context "Rust 结构体字段借用" --limit 3
learningwiki concept tree
learningwiki concept list --level domain
learningwiki concept list --parent rust
learningwiki concept find "ownership" --json
learningwiki concept get rust-ownership-borrowing
learningwiki session list --concept rust
learningwiki session list --provider codex --source-session-id example-thread --json
learningwiki session list --from 2026-12-15T00:00:00+08:00 --to 2026-12-22T00:00:00+08:00
learningwiki session get s-rust-01
learningwiki doubt list
learningwiki doubt list --status unknown --concept rust
```

终端默认按时间线列出会话。上下文和详情分开呈现「AI 讲解」「我的关注」「我的表达（经整理）」，展示表达类型与不确定语气。概念树在每个父级下显示共享 Topic，并标明多父级。查看下页时沿用原条件并传 `--cursor`。

## 本地写入

在空测试库试用[联合创建样例](examples/pod.create.json)。第二条会实际写入，重复创建可能产生多条记录。

```bash
learningwiki session upsert --dry-run --file docs/examples/pod.create.json
learningwiki session upsert --json < docs/examples/pod.create.json
```

## 配置

使用 TOML 配置。用 `learningwiki config path` 查看配置文件位置，`learningwiki config show` 查看生效路径。配置文件按 `--config`、`LEARNINGWIKI_CONFIG`、系统默认值的顺序选择。完整可复制的注释模板见 [config.example.toml](config.example.toml)。

| 平台 | 默认配置文件 | 默认数据库 |
|---|---|---|
| Linux | `~/.config/learningwiki/config.toml` | `~/.local/share/learningwiki/learningwiki.db` |
| Windows | `%APPDATA%\learningwiki\config.toml` | `%LOCALAPPDATA%\learningwiki\learningwiki.db` |
| macOS | `~/Library/Application Support/learningwiki/config.toml` | `~/Library/Application Support/learningwiki/learningwiki.db` |

Linux 支持 `XDG_CONFIG_HOME` 和 `XDG_DATA_HOME`。Windows、macOS 升级时，若新位置不存在且旧默认库非空，继续使用旧库，不自动搬迁。显式指定的 `storage.path` 优先。

路径支持 `~/`，Windows 也支持 `~\`。Windows 使用本地盘符，在 TOML 中用单引号保留反斜杠，例如 `path = 'D:\个人资料\learningwiki.db'`。Windows 使用 `token_env`，Linux 和 macOS 也可用权限为 0600 的 `token_file`。

### 常驻服务器

```toml
mode = "local"

[server]
listen = "127.0.0.1:8765"
# 公网反代下启用 Web（或 OAuth）时建议填写对外 HTTPS 地址，用于放行同源 Origin 并启用 Secure Cookie
public_url = "https://wiki.example.com/mcp"
# 如需在公网反代下启用 Web 并记录真实访客 IP，填写本机反代地址
trusted_proxies = ["127.0.0.1/32", "::1/128"]

[auth]
token_env = "LEARNINGWIKI_TOKEN"

[web]
# 开启后在同一端口提供 Web API v1（/api/v1/*）与页面（/），默认 false
enabled = true

[log]
# 可选：stderr 结构化运行日志级别（debug/info/warn/error，默认 info）与格式（json/text，默认 json）
# 也可通过环境变量 LEARNINGWIKI_LOG_LEVEL / LEARNINGWIKI_LOG_FORMAT 临时覆盖
level = "info"
format = "json"
```

可用 `[storage]` 下的 `path` 覆盖数据库路径；Web 会话、热更新站点设置、访问记录和脱敏 MCP 工具调用记录独立存放在同目录的 `web.db`（也可用 `[web] state_path` 自定义）。常驻服务的运行日志统一输出到 `stderr`（包含启停生命周期、`/mcp` 与 `/api/v1/*` 访问摘要、脱敏后的鉴权失败分类原因、MCP 工具调用耗时与结果、panic 恢复与未预期内部错误），绝不写入 `stdout` 或打印凭据与学习正文；`mcp stdio` 模式默认仅输出 `error` 级别日志，排障时可用 `LEARNINGWIKI_LOG_LEVEL=debug` 临时提升级别。`learningwiki auth generate` 生成一次可复制的 `lw_` 前缀随机凭据，随机部分使用 32 字节安全随机数做 Base64URL 编码。生成不自动修改当前凭据。通过服务环境注入 Token，或改用 `[auth]` 下的 `token_file` 指向受限文件。两种来源互斥，默认读 `LEARNINGWIKI_TOKEN`。配置仅记录变量名或路径。不要把值放入 URL、命令行参数、仓库或日志。

`learningwiki mcp http` 在 `/mcp` 提供 Streamable HTTP；启用 `[web] enabled = true` 时同时在根路径提供 Web API v1 与站点入口。同时在同一端口提供无鉴权探针：`GET /healthz`（进程存活，不查数据库）与 `GET /readyz`（2 秒超时下检查 `learningwiki.db`，启用 Web 时一并检查 `web.db`，失败返回 `503` 且仅在 `stderr` 记录错误原因，不暴露内部细节）。推荐单机反代链路为

```text
https://wiki.example.com/      → 反向代理 → http://127.0.0.1:8765/      （Web UI 与 /api/v1/*）
https://wiki.example.com/mcp   → 反向代理 → http://127.0.0.1:8765/mcp   （MCP Streamable HTTP）
```

- 代理终止 TLS，限制外部 Host、请求大小和频率，保留 Authorization 和 Origin，回源 Host 设为实际回环地址；若启用 Web 审计 IP 收集，在反代显式覆盖 `X-Real-IP`（例如 Nginx：`proxy_set_header X-Real-IP $remote_addr;`）并在 `server.trusted_proxies` 中声明反代地址。后端端口应仅对本机或受控内网开放。不要无条件信任转发头。
- 直连公网时显式设置 `server.listen`、`server.tls_cert_file` 和 `server.tls_key_file` 以启用 HTTPS（证书与私钥必须同时配置）。常驻服务同时支持用环境变量覆盖常用项：`LEARNINGWIKI_LISTEN`、`LEARNINGWIKI_PUBLIC_URL`、`LEARNINGWIKI_TRUSTED_PROXIES`（逗号分隔）、`LEARNINGWIKI_WEB_ENABLED`（`true`/`false`/`1`/`0`），优先级高于配置文件。
- HTTP 即使监听回环也校验每个请求，包括工具发现。未启用 OAuth 时缺少静态凭据拒绝启动。静态 Token 校验使用恒定时间比较。校验 Host 和已提供的 Origin，默认拒绝未获允许的跨源请求（配置 `server.public_url` 时同时允许该外部同源 Origin），禁止用通配来源放行。无 Origin 的原生客户端仍需鉴权。详见 [Streamable HTTP](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http) 和 [RFC 6750](https://www.rfc-editor.org/rfc/rfc6750.html)。
- 单 Token 可读写全库，泄露时生成新值，替换服务凭据并重启，随后更新每个客户端。静态 Token 面向远程 CLI、Codex 等可预配凭据的客户端。

### 适配 ChatGPT / Gemini 网页版（OAuth 2.1 资源服务器）

网页版 MCP 客户端通常仅支持 OAuth 2.1，不支持手填静态 Token。`learningwiki` 可作为标准 **OAuth Resource Server（RS）**，将登录与发证交给外部 IdP（Authorization Server，如 Auth0、Logto、Authentik、Keycloak 等），同时可选保留静态 Token 给远程 CLI / Codex 使用（双轨并存）：

```toml
mode = "local"

[server]
listen = "127.0.0.1:8765"
# 启用 OAuth 时必填：对外暴露的规范 HTTPS 地址，用于 RFC 9728 发现与 JWT aud 校验
public_url = "https://wiki.example.com/mcp"

[auth]
# 可选：继续为远程 CLI 和 Codex 提供静态 Token；若省略此项且未设 LEARNINGWIKI_TOKEN 则为纯 OAuth 模式
token_env = "LEARNINGWIKI_TOKEN"

[auth.oauth]
enabled = true
issuer = "https://your-tenant.auth.example.com/"
# 可选：留空时启动自动通过 issuer 的 RFC 8414 / OIDC 元数据发现 jwks_uri
jwks_url = ""
# 必填：允许访问本知识库的个人账号 sub 白名单（单人系统核心防线）
allowed_subjects = ["auth0|65f1a2b3c4d5..."]
# 可选：限制 JWT 必须包含的 scope，留空则不限制
required_scopes = ["wiki"]
```

接入要点：
- **外部 IdP 配置**：创建一个代表本服务的 API / Resource，Identifier 设为 `server.public_url`（确保签发带 `aud` 的 JWT 而非不透明串）；为 ChatGPT 开启 **RFC 7591 动态客户端注册（DCR）** 与 **RFC 8707 `resource` 参数兼容**；允许发放 Refresh Token；**关闭公开注册**并记下个人账号的 `sub` 填入 `allowed_subjects`。若 Gemini 连接器需要预注册静态客户端，在同一 IdP 中新建应用并放行其回调地址即可。
- **反向代理路径**：除 `/mcp` 外，必须同时把 `/.well-known/oauth-protected-resource`（含 `/mcp` 后缀）转发给 `learningwiki`，该发现端点按 [RFC 9728](https://www.rfc-editor.org/rfc/rfc9728.html) 公开响应并自带 CORS 头，不应拦截。
- **校验行为**：`learningwiki` 只接受非对称算法（RS*/PS*/ES*/EdDSA）签名的 JWT，严格校验 JWKS 签名、`iss`、`exp`、`aud`（匹配 `public_url`）、`sub` 白名单与 `required_scopes`。远程 CLI 暂仅支持静态 Token，不在 `remote` 模式启用 OAuth。

#### 在 Web 中管理 MCP OAuth

1. 在 `local` 模式配置 `server.public_url`、静态令牌和 `[web] enabled = true`，启动 `learningwiki mcp http`。使用静态令牌登录，进入「设置 → OAuth 鉴权」。纯 OAuth 服务没有 Web 管理员登录入口。本机 `learningwiki web` 仍编辑文件默认值。
2. 填写 Issuer 和至少一个允许访问的用户标识（令牌中的 `sub`），按需添加必需权限。点击「测试连接」可验证尚未保存的草稿。手填 JWKS 地址会跳过授权服务器发现，只测试指定的公钥集。在线配置仅支持公网 HTTPS，禁止重定向，内网身份提供商请用文件配置。
3. 打开启用开关，点击「保存并应用」，再次输入管理员访问密钥。新请求立即使用新策略，已在处理的请求继续使用原策略。测试只覆盖服务端发现与验签公钥加载，仍需用真实客户端验证外部反代、令牌受众和权限。
4. 关闭后保存可保留表单内容。选择「恢复使用配置文件」会重新校验并应用**本次进程启动时**读取的整组 `[auth.oauth]`。手工改动文件需重启后才能读取。保存或恢复失败时保留原策略。

Web 配置整体覆盖文件默认值，包含显式关闭的状态。常驻服务启动时即使关闭 Web 界面也会打开 `web.db` 并读取覆盖。文件本身仍须通过启动校验。启动时授权服务器不可用且已配置 Web 和静态令牌时，服务仅接受静态令牌。修复后重新应用配置或重启以恢复 OAuth。

**升级与备份**  Web 状态库自动升级到版本 4。每个独立实例请使用独立的 `web.state_path`。`learningwiki backup` 只备份学习库，升级前请停止访问该状态库的进程，单独备份 `web.db` 和配置文件，妥善保护其中的会话、授权策略和 MCP 调用记录。丢失或更换状态库可能重新启用文件中的旧策略。回退旧版本时同时恢复升级前的状态库。

### 个人电脑

在本机的配置文件里选择远程模式

```toml
mode = "remote"

[remote]
url = "https://wiki.example.com/mcp"

[auth]
token_env = "LEARNINGWIKI_TOKEN"
```

远程 CLI 只访问配置的服务，非回环地址要求 HTTPS，禁止跨源转发凭据。不会创建本地库、执行迁移或在失败时自动回退。`learningwiki doctor` 检查配置和连接，远程只做只读握手和工具发现。本地检查数据库版本、外键和 FTS5 能力。`learningwiki backup <path>` 仅在数据库所在机器运行，目标已存在时拒绝覆盖。

Codex 也可直接使用远程 MCP，独立于 CLI 配置。按 [Codex MCP 配置](https://github.com/openai/codex/blob/main/codex-rs/config/src/mcp_types.rs) 在客户端配置中设置

```toml
[mcp_servers.learningwiki]
url = "https://wiki.example.com/mcp"
bearer_token_env_var = "LEARNINGWIKI_TOKEN"
```

### 纯本地 stdio

本机已有 local 库时，受信任的客户端可以直接启动 `learningwiki mcp stdio`。依靠启动用户的文件权限，不额外鉴权、不读取 HTTP 凭据、不开端口。stdout 专用于 MCP，日志写 stderr。下面的 Codex 配置与远程示例二选一。

```toml
[mcp_servers.learningwiki]
command = "learningwiki"
args = ["mcp", "stdio"]
```

本地 stdio 访问本机库。要使用服务器上的数据，请选上面的远程 HTTP 接入。

### 本机启动 Web 服务

本机无需配置 `LEARNINGWIKI_TOKEN` 即可直接启动 Web API 与本机管理入口（同时兼容 `mode = "local"` 与 `mode = "remote"`）：

```bash
learningwiki web
learningwiki web --listen 127.0.0.1:8766 --no-open
```

- 默认绑定 `127.0.0.1:8766`（端口占用时启动失败，传 `--listen 127.0.0.1:0` 可自动分配空闲端口），并在内存中签发 60 秒有效、仅限使用一次的本地登录码（`/auth/local?code=...`），自动拉起默认浏览器兑换 `HttpOnly` 会话 Cookie 后跳转首页。
- 纯本机回环直连模式下自动忽略转发头、自动解锁本机 `config.toml` 可视化读写与诊断/备份接口（`/api/v1/local/*`），并可直接访问 `/docs`（Scalar 交互式文档）与 `/openapi.json`；公网 `mcp http` 模式不注册 `/auth/local` 与 `/api/v1/local/*`，且 `/docs` 与 `/openapi.json` 需管理员登录后才可访问。
- 前端本地开发联调时，先启动 `learningwiki web --listen 127.0.0.1:8766 --no-open`，再运行 `pnpm --dir web dev`（Vite 默认将 `/api`、`/auth` 代理到 `127.0.0.1:8766`，保持同源 Cookie 与 Origin 防护一致）。
- 完整接口契约与匿名只读配置见 [Web API v1](web-api.md) 与 [OpenAPI 3.1](openapi.json)。

## Docker 部署

仓库根目录提供多阶段构建的 [Dockerfile](../Dockerfile)（Node 24 + Go 1.27.5 + Alpine，内嵌完整前端并以非 root 用户运行）与独立 [compose.yaml](../compose.yaml)，不绑定特定反向代理。

### 快速启动（无需 `config.toml`）

```bash
cp .env.example .env
# 编辑 .env，填入高熵 LEARNINGWIKI_TOKEN；若通过 HTTPS 反代对外提供 Web UI，同时取消注释并填写 LEARNINGWIKI_PUBLIC_URL
docker compose up -d --build
```

默认行为：
- 容器数据卷 `/data` **只保存数据库文件**（`learningwiki/learningwiki.db` 与 `learningwiki/web.db`），不往数据卷中自动生成 `config.toml`；任何时候修改 `.env` 后执行 `docker compose up -d` 都会立即生效。
- 启动入口脚本（[docker-entrypoint.sh](../scripts/docker-entrypoint.sh)）会在启动前幂等执行 `learningwiki init` 完成首次建库或镜像升级迁移，随后用 `exec` 启动 `learningwiki mcp http`。
- 未挂载外部 `config.toml` 时，容器默认以环境变量补齐 `LEARNINGWIKI_LISTEN=0.0.0.0:8765`、`LEARNINGWIKI_WEB_ENABLED=true`，并默认设置 `LEARNINGWIKI_TRUSTED_PROXIES=127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7`，以开箱兼容宿主机反代、Docker 反代容器与常见私网网桥。
- 内置 `HEALTHCHECK` 与 Compose `healthcheck` 定期探查容器内 `http://127.0.0.1:8765/readyz`。

### 对接外部反向代理

- **宿主机反代（Nginx / Caddy 等）**：保留 [compose.yaml](../compose.yaml) 默认的 `127.0.0.1:8765:8765`，不要省略 `127.0.0.1:`（否则 Docker 写入的 iptables 转发规则会绕过 UFW/firewalld 把明文端口暴露到公网）。反代回源到 `http://127.0.0.1:8765` 并覆盖 `X-Real-IP`。
- **反代容器（Traefik / Nginx Proxy Manager / 1Panel 等）**：可删除 `ports`，将 `learningwiki` 接入反代所在的外部 Docker 网络，反代直接回源到 `http://learningwiki:8765`。
- **HTTPS 反代与 Web 登录**：务必在 `.env` 中设置 `LEARNINGWIKI_PUBLIC_URL=https://你的域名/mcp`，使服务放行外部 HTTPS 同源 `Origin` 并启用 `Secure` 会话 Cookie。
- **收窄或关闭代理信任**：如需在多人共享大内网中收窄白名单，在 `.env` 中显式指定 `LEARNINGWIKI_TRUSTED_PROXIES=<反代IP或CIDR>`；显式留空（`LEARNINGWIKI_TRUSTED_PROXIES=`）则不信任任何转发头。

### 使用只读 `config.toml`（OAuth 2.1 等进阶配置）

仅当需要配置 `[auth.oauth]` 等复杂嵌套选项时，按需挂载只读配置文件并声明 `LEARNINGWIKI_CONFIG`（便于 `docker compose exec` 下的维护命令复用同一配置）：

```yaml
services:
  learningwiki:
    environment:
      - LEARNINGWIKI_CONFIG=/etc/learningwiki/config.toml
    volumes:
      - lw_data:/data
      - ./config.toml:/etc/learningwiki/config.toml:ro
```

挂载 `config.toml` 后，容器入口不会再注入默认监听/代理环境变量，完全以配置文件为准（显式传入的环境变量仍按最高优先级覆盖）；请在 `config.toml` 中设置 `listen = "0.0.0.0:8765"`、`storage.path = "/data/learningwiki/learningwiki.db"` 与所需的 `trusted_proxies`。

### 容器内维护与备份

```bash
# 查看健康检查与数据库状态
docker compose exec learningwiki learningwiki doctor
# 在线快照备份学习库到数据卷（web.db 需停服后另行备份）
docker compose exec learningwiki learningwiki backup /data/backup-$(date +%F).db
```

升级容器时先停止写入并备份学习库与 `web.db`，再重新构建或拉取新镜像并 `docker compose up -d`；容器内不启用自更新，统一通过重建镜像升级。

## Web 版本与更新

登录后点击侧栏版本号，或进入「设置 → 关于与更新」。这里显示提供当前页面的 Web 服务版本、构建时间、提交、Go 版本与平台。连接远程 MCP 时，更新本机 Web 不会改动远程服务器。

- 「检查更新」读取官方 GitHub Releases 最新稳定版清单。自动检查默认关闭，开启后仅在当前浏览器使用期间触发，同一服务进程会复用 24 小时内的成功结果。不会自动安装。
- 安装前阅读更新日志，按发布说明备份学习库、Web 状态库和配置。只有安装脚本管理的发布版支持安装，开发构建请重新编译。确认后后台下载、校验并替换程序，关闭标签页不影响任务。安装不执行学习库迁移。
- 回环地址上的独立 `learningwiki web` 支持「立即重启」。服务停止接收请求，等待在途请求结束，关闭数据库后按原配置路径和实际监听地址启动新版。页面会等待目标版本并刷新。重启会短暂中断服务，端口冲突或新版启动失败时请检查终端，按原参数手动启动。没有自动回滚。其他 MCP 进程需要单独重启。
- 常驻 `learningwiki mcp http` 默认只允许查看与检查。在配置文件的 `[web]` 下显式设置 `allow_self_update = true` 并重启后，已登录管理员可以替换服务程序。仅在信任所有管理员且允许服务账号写入程序目录时开启。此权限不能通过网页授予。安装后通过原服务管理器重启。容器部署请更新镜像。

## 数据库备份、升级与恢复

学习库和 Web 状态库分开管理。在数据库所在机器上操作，先核对 `learningwiki config path` 和 `learningwiki config show` 指向的实际路径。使用自定义配置时，操作原库的命令都要带上 `--config` 指定该文件。验证副本时改用独立配置。

### 升级前

1. 停止对原库的写入，关闭相关 MCP、Web 进程，保存旧程序和配置。使用**升级前的程序**运行 `learningwiki backup /备份目录/wiki-before.db`。父目录必须存在，目标文件必须是新路径。这个快照只包含学习库。
2. 如果启用了 Web，另行备份 `web.state_path` 指向的状态库和配置。关闭所有连接后将库文件及仍存在的同名 `-wal`、`-shm` 文件一起保存。状态库含登录会话、站点设置和日志，备份目录应仅本人可访问。
3. 将学习库快照复制到单独的验证目录，准备一个只指向这个副本的配置文件，例如 `/验证目录/config.toml`。

```toml
mode = "local"

[storage]
path = "/验证目录/wiki.db"
```

用旧程序执行 `learningwiki --config /验证目录/config.toml doctor` 和 `learningwiki --config /验证目录/config.toml session list --json`，确认能打开并核对已知记录。保留原始快照。

### 升级和回退

按发布说明更换程序。若学习库需要升级，确认路径和备份后运行 `learningwiki init`，再运行 `learningwiki doctor`。Web 状态库在对应 Web 服务启动时自动升级。程序会拒绝打开类型不符或版本过高的库。

若升级失败，先停止服务并保留现场。迁移事务失败会回滚这一轮 SQL 及版本号。若已升级成功后需要回退，使用旧程序、旧配置和升级前的副本，在独立目录验证后切换路径。不要手动调低 `user_version`，也不要把不同时间点的数据库与 WAL 文件混用。回退到快照会丢失快照之后的写入，切换前先确认这段期间的数据如何保留。
