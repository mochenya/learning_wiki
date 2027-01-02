# 后端工程与维护指南

本文件面向后端研发与维护，补充根 [AGENTS.md](../../AGENTS.md) 中的低频细则。接口契约见 [CLI 与 MCP 接口](../api.md)，备份与恢复见[使用与部署](../usage.md#数据库备份升级与恢复)。

## 按改动选择验证

日常改动先跑受影响包的 `go test`。准备合并时运行 `make check`（首次运行会下载固定版本工具，不依赖 Node）。

| 改动 | 需要保护的行为 | 额外验证 |
|---|---|---|
| 表达、疑惑、补丁合并 | 历史表达保真，修正追加，重复补丁不改时间 | `make fuzz`（可用 `FUZZTIME=30s` 调整时长） |
| 写入字段、枚举、查询参数 | CLI、MCP 与 Web 字段、上下限、错误定位一致 | 同步 Go、JSON Schema、文档与样例，跑 `make contract-check` |
| Web 路由、请求或响应 | 路径兼容，合法 ID 不被集合路由占用，权限不变 | `make openapi`、`make web-api` 检查差异，跑 `make contract-check` 与 `make web-check` |
| 鉴权、登录、静态资源、服务启停 | 匿名/管理员权限、本机授权、退出与重启行为 | `make web-e2e`（环境准备见 [web/AGENTS.md](../../web/AGENTS.md)） |
| 查询、排序、索引 | 时区与纳秒精度、并列顺序、空页、后代去重、同场多条疑惑 | 同机对比改动前后 `make bench`，记录数据量、耗时与分配字节数 |
| 表结构、迁移、事务 | 升级可重开，失败回滚旧数据与版本，关联与索引同步回滚 | 临时库跑 `go test -race ./internal/dbutil ./internal/sqlite ./internal/webstate ./internal/app` |

`make contract-check` 需要已安装前端依赖，用于核对写入字段/枚举、工具入口、跨端参数边界、OpenAPI 与生成类型；字段含义、英文说明、样例和旧客户端兼容性仍需人工核对。

## 扩展用例与契约细则

- **入口与 `app.Caller`**：本地和远程共用 [app.Caller](../../internal/app/caller.go)。CLI 显式传入的零值必须交给校验器（如 `--limit 0` 不得当作省略）。只读工具在 [query.go](../../internal/app/query.go) 声明字段与 `QueryInput` 键，Web 用 `app.Query[T]` 取得具体类型；跨入口共享的翻页或聚合放在 `app`。
- **原始 JSON 写入校验**：保留缺省字段、`[]`、`null` 与非法值之间的差异；拒绝未知键、`null` 和尾随 JSON；机械校验报错需给出字段、原因和修复提示。纯业务判断放 `domain`，事务与跨表写入放 `app` / `sqlite`。
- **SQLite 与检索**：使用本地磁盘、WAL、逐连接外键和有限忙等待；写事务先锁定再读取，联合创建、关联更新与 FTS5 索引同成同败。FTS5 trigram 配合短词子串匹配，按表达、疑惑和关注点选片段后恢复原顺序。时间线先读候选 ID 与时间在 Go 中按实际时刻排序再加载正文，疑惑按批过滤（遇到稀有状态可能扫完全部候选）。`make bench` 使用 1000 / 10000 条模拟会话，不对跨机器设绝对耗时门槛。
- **MCP 工具描述预算**：按稳定顺序注册。英文描述仅写调用时机、语义边界、覆盖方式和 ID 来源：工具 20–40 tokens，字段 ≤15 tokens（高风险字段可放宽至约 20），实际工具列表常驻开销目标 <1,000 tokens。读取标只读，写入允许替换字段，创建 Session 不承诺幂等。
- **Web API / Huma 契约**：Operation 声明中文 `Summary`、`Description` 与 `Errors`；导出模型与查询参数按需补简洁中文 `doc`（聚焦格式、边界、副作用和易混语义）；时间字段标 `format:"date-time"`；跨包导出模型避免 OpenAPI 重名；`PATCH` 局部更新指针字段必须带 `omitempty`。

## 如何增加 SQLite 迁移

学习库（`learningwiki.db`）和 Web 状态库（`web.db`）各自维护 `user_version`，版本号互不耦合。`learningwiki init` 才创建或升级学习库；`web.db` 在启用 Web 入口时自动打开并升级。

1. 在 [sqlite/migrations](../../internal/sqlite/migrations) 或 [webstate/migrations](../../internal/webstate/migrations) 追加连续三位编号的 SQL 文件，严禁修改已发布脚本；脚本末尾设置 `PRAGMA user_version` 为十进制版本号。
2. [迁移器](../../internal/dbutil/migrate.go) 会校验标志表，拒绝未知非空库与更高版本库。标志表必须在所有受支持历史版本中存在；多版本升级共用同一事务，脚本内不要单独提交或切换 WAL。
3. 用旧脚本建临时库写入代表性数据，验证升级后的读取、约束、再次打开，并保留中途失败回滚测试（参考 [webstate/migrate_test.go](../../internal/webstate/migrate_test.go) 与 [dbutil/migrate_test.go](../../internal/dbutil/migrate_test.go)）。
4. 在 [CHANGELOG.md](../../CHANGELOG.md) 写明影响的库、触发时机、是否需停机与恢复方式；演练恢复时另选目录，不覆盖原库。
