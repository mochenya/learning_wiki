# 发版与依赖维护

构建与 CI 具体实现以 [Makefile](../../Makefile)、[scripts/build.sh](../../scripts/build.sh)、[.github/workflows/](../../.github/workflows) 和 [.goreleaser.yaml](../../.goreleaser.yaml) 为准，本文件只记录需要人工遵守的版本、发版与维护纪律。

## 版本号与标签规则

- 按 [SemVer](https://semver.org/lang/zh-CN/) 手动定版：0.x 阶段修复升修订号，新增功能或不兼容改动升次版本号；1.0 起不兼容改动升主版本号。定版前核对 CLI 参数与 JSON、MCP 工具契约、配置和数据升级路径。
- SQLite `user_version` 只随结构迁移递增，与程序版本号独立。
- 干净标签 `v0.1.0` 构建版本为 `0.1.0`；开发构建（`0.1.0-3-gabc1234`、`dev-gabc1234`、`-dirty`、`dev`）仅作源码追溯，不参与版本排序。
- 每个发布提交只打一个附注标签，接受 `vX.Y.Z` 与 `vX.Y.Z-rc.N`。**已发布标签不得移动**。

## 发布步骤

1. 整理 [CHANGELOG.md](../../CHANGELOG.md) 的未发布条目，补齐版本与日期，注明不兼容改动、备份与迁移要求；提交后运行 `make check`、`make web-check`、`make contract-check`。
2. 确认工作区干净，在目标提交上创建附注标签，例如 `git tag -a v0.3.0 -m "Release v0.3.0"`。本地创建标签不会触发发布；确认无误后再推送标签（推送 `v[0-9]*` 标签会触发 `.github/workflows/release.yml`）。
3. 需本地核对产物时：
   - `make dist` 构建当前目标平台产物到 `dist/`，核对 `version --verbose` 输出（不推送标签或上传产物）。
   - 全平台预演需使用 [.github/workflows/release.yml](../../.github/workflows/release.yml) 中固定版本的 GoReleaser 与已配置 GitHub 远程的仓库，在干净标签提交执行 `goreleaser check && goreleaser release --skip=publish`（输出至 `dist/release/`，已有目录需先移走；交叉编译不验证目标平台运行行为）。

## 依赖与周期维护

- 每周审查 [.github/dependabot.yml](../../.github/dependabot.yml) 提出的 Go 模块与 Actions 更新；修订版可分组审查，涉及 MCP、鉴权、SQLite 或序列化的变更重点核对兼容性，并在提交中写明原因与验证范围。
- [.github/workflows/maintenance.yml](../../.github/workflows/maintenance.yml) 定期覆盖 `go.mod` 最低 Go 版本测试、表达历史模糊测试与 `make vuln`（也可手动触发）。收到漏洞报告时核实调用路径与修复版本，优先做最小升级并复扫。
- 每月检查 [Makefile](../../Makefile) 中固定的 `go run …@版本` 检查工具与 Go 支持范围；检查工具保持通过 `go run` 独立执行，不引入应用 `go.mod`。
- 合并前写清用户可观察变化、兼容性、已验证范围与回退方式。
