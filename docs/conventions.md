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
