# 更新日志

按 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 组织，版本规则见[开发规范](docs/conventions.md#构建与发布)。

## [Unreleased]
## [0.1.1] - 2026-12-22

### 新增

- Linux、macOS 和 Windows 可用安装脚本安装发布包，通过 `learningwiki update` 检查或升级版本。
- v0.1.0 用户首次升级时请先移走旧程序或另选安装目录，按[安装指南](docs/usage.md)安装新版。

## [0.1.0] - 2026-12-22

### 新增

- 通过本地 CLI、stdio 或 HTTP MCP 检索和维护学习会话与概念，支持远程 CLI。
- 支持 SQLite 本地存储、全文检索、诊断和备份。
- 提供 Make 构建、安装和本地发布命令。可用 `--version` 快速查询版本，用 `version --verbose` 查看构建信息。

### 变更

- CLI 和 MCP 统一报告构建版本，取消固定的 `0.1.0-dev`。原有 `version --json` 仍返回字符串。
