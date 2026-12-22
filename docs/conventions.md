# 开发规范

[接口](api.md) · [领域规则](domain.md) · [样例](examples/README.md) · [使用与部署](usage.md)

## 单二进制与依赖方向

```text
cmd/learningwiki/     组装依赖、进程退出
internal/
  cli/                Cobra 命令和终端展示，业务命令支持 --json
  config/             TOML、XDG、凭据
  transport/          官方 Go SDK，stdio、HTTP 与远程 MCP 客户端
  app/                共享用例、读写契约、检索排序与事务边界
  domain/             纯 Go 合并、引用与 DAG 校验
  sqlite/             database/sql + modernc.org/sqlite，迁移与索引
```

本地 CLI 和 MCP 共享用例。远程 CLI 走 MCP，不接触本地库。入口只处理参数、协议和展示。接口按消费方实际需求定义，显式传入依赖。领域规则不依赖 SDK 或 SQL。

## 数据与工具契约

- SQLite 使用本地磁盘、WAL、逐连接外键和有限忙等待。写事务先锁定再读取，联合创建、更新关联与全文索引同成同败。事务内不做网络请求。内嵌迁移按版本追加，升级前备份。
- FTS5 trigram 检索配合短词子串匹配。按用户表达、疑惑和关注点选片段，再恢复表达顺序。父级聚合去重，共现只算直接关联。V1 不引入向量服务。
- 写入字段与 Schema 同步测试。拒绝未知键、null 和尾随 JSON。区分字段缺省和空数组。机械校验报错给出字段、原因和修复方法。
- MCP 工具按稳定顺序注册。英文描述只写调用时机、语义边界、覆盖方式和 ID 来源，工具 20～40 tokens，字段 ≤15 tokens，高风险字段可放宽至约 20。以实际工具列表测量常驻开销，目标 <1,000 tokens。读取标只读，写入允许替换字段，创建 Session 不承诺幂等。

## 编码与提交

- 遵循 [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) 和 [Go Doc Comments](https://go.dev/doc/comment)。导出函数、方法、接口及接口方法按 Go Doc 写简洁中文注释，说明调用契约、返回值或副作用。内部只解释不直观的约束和取舍，不复述实现。
- 传递请求上下文，及时释放资源，保留可判断的错误原因。日志只写 stderr，不泄露凭据和学习正文。
- 按风险测试。领域规则用表驱动测试，存储用临时库验证回滚、补丁和检索，入口用同一批夹具对比 CLI、stdio、HTTP。涉及共享状态再跑竞争检测，禁止在个人库做写入测试。
- 提交前格式化改动文件，执行 `go vet ./...`、`go test ./...`。按独立变更使用 [Conventional Commits](https://www.conventionalcommits.org/zh-hans/v1.0.0/)，例如 `feat(session): 支持联合创建概念`、`fix(search): 补齐中文短词匹配`。

## 构建与发布

- 用 `make help` 查看入口。`make build` 生成本机程序，`make test` 跑测试，`make check` 跑 vet 和测试，`make fmt` 格式化整个模块。`make clean` 清理本项目在 `bin/`、`dist/` 的构建产物，保留已安装的程序。
- Make 调用 `scripts/build.sh`，关闭 CGO，使用 `-trimpath`，通过链接器的 `-X` 设置 `internal/buildinfo` 中的字符串变量。CLI 与 MCP 两端共享版本。发布构建额外使用 `-s -w` 精简调试信息。
- 发布版本以 Git 标签为准。干净的 `v0.1.0` 构建为 `0.1.0`，之后的开发构建如 `0.1.0-3-gabc1234`，表示从该标签起多了 3 次提交。没有可用标签时用 `dev-gabc1234`，有改动（含未跟踪文件）追加 `-dirty`，无 Git 信息时用 `dev`。开发标识只用来追溯源码，不参与版本排序。
- 按 [SemVer](https://semver.org/lang/zh-CN/) 手动选版本。首版计划为 `v0.1.0`。0.x 阶段修复升修订号，新增功能或不兼容改动升次版本号。1.0 起不兼容改动升主版本号。检查 CLI 参数与 JSON、MCP 工具契约、配置和数据升级路径。SQLite 的 `user_version` 只随数据库结构迁移递增。

### 发布步骤

1. 整理 [CHANGELOG](../CHANGELOG.md) 的未发布条目，补版本和日期，注明不兼容改动、备份与迁移要求。提交后执行 `make check`。
2. 确认工作区干净，在目标提交上创建附注标签，例如 `git tag -a v0.1.0 -m "Release v0.1.0"`。每个发布提交只用一个版本标签，候选版可用 `v0.1.0-rc.1`。已发布标签不得移动。
3. 运行 `make dist`，核对 `dist/` 下带版本和平台的二进制的 `version --verbose` 输出。该命令仅构建当前目标平台，不推送标签或上传产物。

### GitHub Actions 与跨平台构建

[CI 工作流](../.github/workflows/ci.yml) 使用最新稳定版 Go，模块最低版本仍由 `go.mod` 声明。推送到 `main` 或向其提交 PR 时，在 Ubuntu 上依次执行 `make check`、`make build` 和 `./bin/learningwiki version --verbose`。

推送以 `v` 和数字开头的标签也会执行相同检查。通过后，[打包脚本](../scripts/package.sh) 对每个目标设置 `GOOS` 和 `GOARCH`，复用 `make dist` 校验版本并交叉编译。标签格式不合法或与当前构建版本不符时，打包失败。只在本地创建标签不会触发 CI。

| 系统 | 架构 | 压缩包内的程序 |
|---|---|---|
| Linux | amd64、arm64 | `tar.gz` 中的 `learningwiki` |
| macOS（darwin） | amd64、arm64 | `tar.gz` 中的 `learningwiki` |
| Windows | amd64、arm64 | `zip` 中的 `learningwiki.exe` |

在 GitHub Actions 对应运行的 Artifacts 区下载 `learningwiki-<标签>`，解压后可在 Linux 上运行 `sha256sum -c checksums.txt` 校验六个压缩包。CI 仅上传构建产物，不创建 GitHub Release。交叉编译只检查能否构建，各平台运行行为仍需在对应平台验证。

在干净的标签提交上，本地可用 `bash scripts/package.sh v0.1.0` 复现打包（替换成实际标签）。需要 Bash、GNU Make、Git、Go、tar、zip 和 sha256sum。输出到 `dist/packages/`，再次打包前先移走该目录。
