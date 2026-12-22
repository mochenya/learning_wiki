# 使用与部署

[接口契约](api.md) · [Agent 技能](../skills/learningwiki/SKILL.md)

## 本地开始

在仓库根目录用 Go 1.26 或更高版本构建。推荐使用 GNU Make 和 POSIX shell，安装了 Git 时会自动写入版本信息。首次运行 `init` 会创建配置和空库，已有配置为 remote 时无需初始化。

```bash
make build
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
| `learningwiki version --verbose` | 版本、提交、Go 版本和目标平台，加 `--json` 返回含 `version`、`commit`、`go_version`、`os`、`arch` 的对象 |

版本查询无需配置或数据库。版本末尾的 `-dirty` 表示构建时工作区有未提交的变化。详见[构建与发布规范](conventions.md#构建与发布)。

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

使用 TOML 配置。用 `learningwiki config path` 查看配置文件位置，`learningwiki config show` 查看生效路径。配置文件按 `--config`、`LEARNINGWIKI_CONFIG`、系统默认值的顺序选择。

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

[auth]
token_env = "LEARNINGWIKI_TOKEN"
```

可用 `[storage]` 下的 `path` 覆盖数据库路径。`learningwiki auth generate` 生成一次可复制的 `lw_` 前缀随机凭据，随机部分使用 32 字节安全随机数做 Base64URL 编码。生成不自动修改当前凭据。通过服务环境注入 Token，或改用 `[auth]` 下的 `token_file` 指向受限文件。两种来源互斥，默认读 `LEARNINGWIKI_TOKEN`。配置仅记录变量名或路径。不要把值放入 URL、命令行参数、仓库或日志。

`learningwiki mcp http` 在 `/mcp` 提供 Streamable HTTP。推荐单机反代链路为

```text
https://wiki.example.com/mcp → 反向代理 → http://127.0.0.1:8765/mcp
```

- 代理终止 TLS，限制外部 Host、请求大小和频率，保留 Authorization 和 Origin，回源 Host 设为实际回环地址。后端端口只允许本机访问。不要无条件信任转发头或关闭回环地址保护。
- 直连公网时显式设置 `server.listen`、`server.tls_cert_file` 和 `server.tls_key_file`，仅提供 HTTPS。V1 非回环监听缺 TLS 拒绝启动。反代与服务部署在同一主机。
- HTTP 即使监听回环也校验每个请求，包括工具发现。凭据缺失则拒绝启动。校验请求 `Authorization: Bearer <token>` 时使用恒定时间比较。校验 Host 和已提供的 Origin，默认拒绝未获允许的跨源请求，禁止用通配来源放行。无 Origin 的原生客户端仍需鉴权。详见 [Streamable HTTP](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http) 和 [RFC 6750](https://www.rfc-editor.org/rfc/rfc6750.html)。
- 单 Token 可读写全库，泄露时生成新值，替换服务凭据并重启，随后更新每个客户端。静态 Token 仅面向可预配凭据的客户端，V1 不实现 [MCP OAuth 授权发现](https://modelcontextprotocol.io/specification/latest/basic/authorization)。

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
