# Learning Wiki · Agent Guide

先读[理念](docs/philosophy.md)、[领域](docs/domain.md)、[开发规范](docs/conventions.md)。按任务查阅[接口](docs/api.md)、[Web API v1](docs/web-api.md)、[样例](docs/examples/README.md)、[使用与部署](docs/usage.md)和[使用技能](skills/learningwiki/SKILL.md)。

- AI 覆盖、用户关注、用户表达、疑惑严格分开。表达语义保真，保留错误和不确定语气，禁止推断掌握度。
- 写入字段、枚举和简短英文说明保持 Go 与 [Session Schema](docs/upsert-session.schema.json)、[Concept Schema](docs/upsert-concept.schema.json) 同步，更新样例。机械规则由代码校验。
- 必要处用清晰中文注释，按改动风险验证，提交遵循 Conventional Commits。
- 不修改或提交根目录历史草稿 `session-wiki-prototype.md`。
