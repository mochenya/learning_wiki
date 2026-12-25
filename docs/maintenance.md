# 后端维护手册

[开发规范](conventions.md) · [接口约定](api.md) · [备份与恢复](usage.md#数据库备份升级与恢复)

## 按改动选择检查

日常改动先运行受影响包的测试。准备合并时用 `make check` 检查 Go 格式、模块文件、静态分析、`go vet` 和竞态。首次运行会下载固定版本的检查工具，Go 检查可以独立于 Node 运行。

| 改动 | 需要保护的行为 | 额外验证 |
|---|---|---|
| 表达、疑惑、补丁合并 | 历史表达保真，修正追加，重复补丁不改时间 | `make fuzz` 对随机输入检查追加与重放，可用 `FUZZTIME=30s` 调整时长 |
| 写入字段、枚举、查询参数 | CLI、MCP 和 Web 的字段、上下限、错误定位一致 | 同步 Go、JSON Schema、文档与样例，执行 `make contract-check` |
| Web 路由、请求或响应 | 操作路径兼容，合法 ID 不被集合路由占用，权限不变 | `make openapi`、`make web-api` 后检查生成差异，执行 `make contract-check` 与 `make web-check` |
| 鉴权、登录、静态资源、服务启停 | 匿名和管理员权限、本机授权、退出与重启行为 | `make web-e2e`，环境准备见[前端规范](conventions.md#前端架构与工程规范web) |
| 查询、排序、索引 | 时区与纳秒精度、并列顺序、空页、后代去重、同场多条疑惑 | 同机对比改动前后的 `make bench`，记录数据量、耗时与每次分配字节数 |
| 表结构、迁移、事务 | 升级可重开，失败保留旧数据与旧版本，关联与索引同步回滚 | 临时库运行 `go test -race ./internal/dbutil ./internal/sqlite ./internal/webstate ./internal/app` |

`make contract-check` 需要安装前端依赖。它核对写入字段和枚举、工具入口、部分跨端参数边界、OpenAPI 与生成类型。字段含义、简短英文说明、示例和旧客户端兼容性仍需人工检查。修复问题时保留能复现原行为的最小测试。

## 如何扩展用例

- 入口只负责参数、权限、协议和展示。CLI 显式传入的零值必须交给校验器，例如 `--limit 0` 不能当作省略。
- 本地和远程共用 [app.Caller](../internal/app/caller.go)。只读工具在 [reads](../internal/app/query.go) 声明字段，在 `QueryInput` 定义对应 JSON 键。Web 用 `app.Query[T]` 取得具体类型。多个入口都需要的翻页或聚合放在 `app`。
- 写入从原始 JSON 开始校验，保留缺省字段、空数组和非法值之间的差异。把纯业务判断放在 `domain`，把事务和跨表写入放在 `app` 与 `sqlite`。远程调用不得置于数据库事务中。
- 修改查询时先核对[排序和分页规则](api.md)。时间线先读候选 ID 和时间，在 Go 中按实际时刻排序，再加载本页正文。疑惑按批过滤，遇到稀有状态可能读完所有候选。基准使用 1000 和 10000 条模拟会话，覆盖上下文、会话、疑惑、概念详情和会话更新，不对不同机器设固定耗时门槛。

## 如何增加迁移

学习库和 Web 状态库各自维护版本，二者的版本号可以相同。`learningwiki init` 才会创建或升级学习库。Web 状态库在启用相应入口时自动打开并升级。

1. 在 [sqlite/migrations](../internal/sqlite/migrations) 或 [webstate/migrations](../internal/webstate/migrations) 追加连续三位编号的 SQL 文件，保留已发布脚本。最后设置 `PRAGMA user_version` 为该文件的十进制版本号。
2. [迁移器](../internal/dbutil/migrate.go) 校验标志表，拒绝未知非空库和更高版本。标志表必须在所有受支持的历史版本中存在。多个待执行版本共用事务，脚本内不要单独提交或切换 WAL。
3. 用旧脚本创建临时库并写入代表性数据，验证升级后的读取、约束、再次打开。保留中途失败的测试，检查版本、数据与表结构一同回滚。可参考 [Web 设备升级测试](../internal/webstate/migrate_test.go) 和 [迁移失败测试](../internal/dbutil/migrate_test.go)。
4. 在更新日志说明影响哪个库、何时触发、是否需要停机、如何恢复。演练恢复时另选目录，不覆盖原库。

## 依赖与发布节奏

- 每周查看 [Dependabot](../.github/dependabot.yml) 提出的 Go 模块和 GitHub Actions 更新。修订版本可以分组审查，涉及 MCP、鉴权、SQLite 或序列化行为的改动重点检查兼容性。每次更新提交应说明原因与验证结果。
- [每周维护工作流](../.github/workflows/maintenance.yml) 也可手动触发。它用 `go.mod` 声明的版本禁用工具链自动升级后运行测试，并在稳定版 Go 上运行模糊测试和 `make vuln`。依赖检查需要访问 Go 漏洞数据库。出现报告时核实调用路径和修复版本，优先做最小升级，复扫并运行受影响的测试。
- 每月检查 [Makefile](../Makefile) 中固定的工具版本与 Go 支持范围。工具通过独立的 `go run …@版本` 执行，升级工具不需要把整套检查依赖加入应用的 `go.mod`。
- 合并前写清用户可观察到的变化、兼容性、已验证范围和回退方式。发布前按[发布步骤](conventions.md#发布步骤)检查标签、更新日志和数据恢复路径。
