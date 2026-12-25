# 开发规范

[后端维护](maintenance.md) · [接口](api.md) · [Web API v1](web-api.md) · [领域规则](domain.md) · [样例](examples/README.md) · [使用与部署](usage.md)

## 单二进制与依赖方向

```text
cmd/learningwiki/     组装依赖、进程退出
internal/
  cli/                Cobra 命令和终端展示，业务命令支持 --json
  config/             TOML、XDG、凭据与原子配置写回
  logging/            统一 log/slog 构造、ctx request_id 自动注入与脱敏辅助
  httpx/              HTTP 服务启停、受信任代理和请求 ID
  transport/          官方 Go SDK，stdio、HTTP 与远程 MCP 客户端
  web/                基于 Gin + Huma v2 的 Web API v1、OpenAPI 3.1、有状态鉴权与 SPA 静态路由
  webui/              go:embed 内嵌前端静态产物（未构建前端时返回 nil 回退占位页）
  webstate/           独立 Web 运行态 SQLite（web.db：会话、动态设置与审计日志）
  app/                共享用例、读写契约、检索排序与事务边界
  domain/             纯 Go 合并、引用与 DAG 校验
  sqlite/             学习库读写、关联、全文索引和时间线查询
  dbutil/             两个 SQLite 库共用的连接配置、库身份校验和事务迁移
web/                  pnpm + Vite + React 19 + TypeScript 前端工程（TanStack Query/Router、Tailwind v4）
```

本地 CLI、MCP 与 Web API 共享用例。远程 CLI 与远程模式下的本地 Web 走 MCP，不接触本地学习库。入口只处理参数、协议、鉴权和展示。Web 运行态独立存放于 `web.db`，不修改学习库表结构。本地 `app.Service` 与远程 `transport.Client` 都实现 `app.Caller`。查询参数和结果转换在 `app` 统一，写入保留原始 JSON 以区分缺省和空值。领域规则不依赖 SDK 或 SQL。

## 数据与工具契约

- SQLite 使用本地磁盘、WAL、逐连接外键和有限忙等待。写事务先锁定再读取，联合创建、更新关联与全文索引同成同败。事务内不做网络请求。内嵌迁移按版本追加，参考[迁移规范](maintenance.md#如何增加迁移)和[备份与恢复](usage.md#数据库备份升级与恢复)。
- FTS5 trigram 检索配合短词子串匹配。按用户表达、疑惑和关注点选片段，再恢复表达顺序。父级聚合去重，共现只算直接关联。V1 不引入向量服务。
- 写入字段与 Schema 同步测试。拒绝未知键、null 和尾随 JSON。区分字段缺省和空数组。机械校验报错给出字段、原因和修复方法。
- MCP 工具按稳定顺序注册。英文描述只写调用时机、语义边界、覆盖方式和 ID 来源，工具 20～40 tokens，字段 ≤15 tokens，高风险字段可放宽至约 20。以实际工具列表测量常驻开销，目标 <1,000 tokens。读取标只读，写入允许替换字段，创建 Session 不承诺幂等。
- Web API v1（Huma / OpenAPI 3.1）模型遵循 OpenAPI 生态规范：Operation 声明中文 `Summary`、`Description` 与 `Errors`；导出模型与查询参数按需补充简洁中文 `doc`（聚焦格式、边界、副作用和易混语义，不写同义废话），时间字段标 `format:"date-time"`，全局关闭数组默认 nullable（`huma.DefaultArrayNullable = false`）。跨包导出模型避免 OpenAPI 重名，PATCH 局部更新指针字段必须带 `omitempty`。变更 Web 契约后运行 `make openapi` 和 `make web-api`，再用 `make contract-check` 检查 [docs/openapi.json](../docs/openapi.json) 与前端类型。

## 编码与提交

- 遵循 [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) 和 [Go Doc Comments](https://go.dev/doc/comment)。导出函数、方法、接口及接口方法按 Go Doc 写简洁中文注释，说明调用契约、返回值或副作用。内部只解释不直观的约束和取舍，不复述实现。
- 传递请求上下文，及时释放资源，保留可判断的错误原因。日志只写 stderr，不泄露凭据和学习正文。
- 按风险选能验证行为的最小范围。合并、引用和 DAG 规则用单测，事务、检索和权限边界用临时 SQLite 与 HTTP 集成测试。用例名或注释说明业务约束，修复可复现缺陷优先补回归测试。避免重复测试框架或追求覆盖率数字。涉及共享状态跑竞态检测（`make check`），禁止在个人库做写入测试。
- 提交前格式化改动文件，按[后端维护手册](maintenance.md)选择验证范围。合并前运行 `make check`。按独立变更使用 [Conventional Commits](https://www.conventionalcommits.org/zh-hans/v1.0.0/)，例如 `feat(session): 支持联合创建概念`、`fix(search): 补齐中文短词匹配`。

## 前端架构与工程规范（`web/`）

浏览器源码和构建目标为 ES2026，面向现代浏览器，不自动补齐新 API。应用使用 TypeScript 7，`tools/openapi` 单独使用生成器所需的 TS 5。

前端是嵌入 Go 单二进制的纯 SPA，使用 **pnpm + Vite + React 19 + TypeScript + TanStack Query v5 + TanStack Router + Tailwind CSS v4 + shadcn/ui + Oxlint + Oxfmt + Vitest**。

```text
web/src/
  app/                路由树、QueryClient、能力守卫（登录/只读/管理员）
    layout/           AppShell（左侧导航与移动端抽屉）
  api/                openapi-typescript 自动生成类型（schema.d.ts）、openapi-fetch 单例与错误封装
  features/           按业务域垂直切片（auth、atlas、concepts、sessions、doubts、audit、settings、search）
  components/
    brand/            BrandMark（可独立替换的站点 Logo 槽位）
    ui/               shadcn/ui 无头交互原语与基础卡片/按钮/Markdown 组件
  lib/                无 React 依赖的纯工具函数（类名合并、日期与枚举展示格式化）
```

- **依赖方向与状态分工**：`app/` → `features/*` → `api/` + `components/` + `lib/`；业务请求放在各模块的 `queries.ts`，统一调用 `src/api/` 客户端，同源请求直接复用 `HttpOnly` Cookie，严禁把访问密钥存入 `localStorage`。服务端数据由 TanStack Query 管理缓存与游标分页，筛选与选中态尽量保留在 URL Search Params。
- **OpenAPI 单真源**：`web/src/api/schema.d.ts` 由 `make web-api` 从 [docs/openapi.json](../docs/openapi.json) 自动生成，禁止手改；开启 TypeScript `strict` 与 `noUncheckedIndexedAccess`，CI 校验规范与生成类型零漂移。
- **Tailwind CSS v4 视觉令牌与文案规范**：在 [web/src/index.css](../web/src/index.css) 通过 `@theme` 集中声明语义化颜色、字体与圆角变量，业务组件禁止散落硬编码色值。界面文案保持清晰、直白、面向使用者，不向界面泄露内部字段名、数据表名或无关比喻，且忠实遵守“不做掌握度评分、四层事实分开展示”的核心原则。
- **注释、静态检查与测试**：遵循前端生态规范，导出组件、Hook、类型与非直观模块使用标准中文 JSDoc/TSDoc（`/** ... */`），内部以简洁 `//` 说明约束与边界。提交前端改动前执行 `make web-check`（`oxfmt --check`、`oxlint`、`tsc --noEmit`、`vitest run`）。Vitest 重点测试纯逻辑（多父级图谱构图、错误解析、权限矩阵），不做脆弱的样式快照测试。
- **浏览器冒烟测试**：首次执行 `pnpm --dir web exec playwright install chromium --only-shell`，再用 `make web-e2e` 构建并验证完整程序。仅覆盖关键跨页面流程，每例独立临时库，按可见行为断言，避免固定等待。
- **单二进制嵌入**：`make web-build` 将 `web/dist` 同步到 `internal/webui/dist`（已被 `.gitignore` 忽略，仅保留 `.gitkeep`），`make build-all` 和发布流程自动打入单二进制；纯 Go 开发与 `go test ./...` 不依赖 Node。

## 构建与发布

- 用 `make help` 查看入口。`make build` 生成 Go 程序，`make build-all` 先构建前端再生成完整单二进制。`make clean` 清理单平台构建产物与临时前端目录，保留 `dist/release/` 中的发布包与 `.gitkeep`。
- `make test` 跑 Go 测试，`make fmt` 格式化 Go 代码，`make check` 检查格式、模块、golangci-lint、go vet 和竞态测试。联网依赖检查、基准和模糊测试独立运行，见[后端维护手册](maintenance.md)。
- Make 调用 `scripts/build.sh`，关闭 CGO，使用 `-trimpath`，通过链接器的 `-X` 设置 `internal/buildinfo` 中的字符串变量。CLI 与 MCP 两端共享版本。发布构建额外使用 `-s -w` 精简调试信息。
- 发布版本以 Git 标签为准。干净的 `v0.1.0` 构建为 `0.1.0`，之后的开发构建如 `0.1.0-3-gabc1234`，表示从该标签起多了 3 次提交。没有可用标签时用 `dev-gabc1234`，有改动（含未跟踪文件）追加 `-dirty`，无 Git 信息时用 `dev`。开发标识只用来追溯源码，不参与版本排序。
- 按 [SemVer](https://semver.org/lang/zh-CN/) 手动选版本。0.x 阶段修复升修订号，新增功能或不兼容改动升次版本号。1.0 起不兼容改动升主版本号。检查 CLI 参数与 JSON、MCP 工具契约、配置和数据升级路径。SQLite 的 `user_version` 只随数据库结构迁移递增。

### 发布步骤

1. 整理 [CHANGELOG](../CHANGELOG.md) 的未发布条目，补版本和日期，注明不兼容改动、备份与迁移要求。提交后执行 `make check`。
2. 确认工作区干净，在目标提交上创建附注标签，例如 `git tag -a v0.1.0 -m "Release v0.1.0"`。每个发布提交只用一个版本标签，候选版可用 `v0.1.0-rc.1`。已发布标签不得移动。
3. 运行 `make dist`，核对 `dist/` 下带版本和平台的二进制的 `version --verbose` 输出。该命令仅构建当前目标平台，不推送标签或上传产物。

### GitHub Actions 与跨平台构建

[CI 工作流](../.github/workflows/ci.yml) 在推送到 `main` 或向其提交 PR 时运行。Ubuntu 使用稳定版 Go，检查生成类型、前端和后端，构建单二进制并验证版本与浏览器流程。macOS 和 Windows 另跑安装与更新测试。[每周维护](../.github/workflows/maintenance.yml) 覆盖最低 Go 版本、表达历史模糊测试和依赖检查。

[发布工作流](../.github/workflows/release.yml) 由推送以 `v` 和数字开头的标签触发。推送前先检查目标提交，确认已准备好对外发布。只在本地创建标签不会触发发布。工作流校验标签与当前提交匹配，接受 `vX.Y.Z` 和 `vX.Y.Z-rc.N`。通过 `make check` 后，[GoReleaser](../.goreleaser.yaml) 交叉编译、打包、生成校验和与发布说明，并在 GitHub Releases 发布。候选版自动标记为预发布。只有发布工作流申请 `contents: write`。

| 系统 | 架构 | 压缩包内的程序 |
|---|---|---|
| Linux | amd64、arm64 | `tar.gz` 中的 `learningwiki` |
| macOS（darwin） | amd64、arm64 | `tar.gz` 中的 `learningwiki` |
| Windows | amd64、arm64 | `zip` 中的 `learningwiki.exe` |

从 GitHub Releases 下载对应压缩包和 `checksums.txt`。Linux 上可用 `sha256sum --ignore-missing -c checksums.txt` 校验已下载的包。交叉编译不验证目标平台运行行为。

本地预演需要 GoReleaser v2.20.6 和配置了 GitHub 远程地址的仓库。在干净的标签提交上执行以下命令，不会上传产物。输出到 `dist/release/`，已有产物时先移走该目录。

```bash
goreleaser check
goreleaser release --skip=publish
```
