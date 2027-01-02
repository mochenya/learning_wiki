# Learning Wiki · Web Agent Guide

本文件仅补充 `web/` 目录下的前端专属约束；共享红线与根目录命令见 [AGENTS.md](../AGENTS.md)。

## 目录与状态边界

```text
src/
  app/            路由树、QueryClient、能力守卫、layout/AppShell
  api/            自动生成类型（schema.d.ts）、openapi-fetch 客户端与错误封装
  features/       业务域垂直切片（auth、atlas、concepts、sessions、doubts、audit、settings、search）
  components/
    brand/        BrandMark（独立可替换站点 Logo 槽位）
    ui/           shadcn/ui 原语与基础组件
  lib/            无 React 依赖的纯工具函数
```

- 依赖方向为 `app/ → features/* → api/ + components/ + lib/`（部分禁引已由 `.oxlintrc.json` 强制）。
- 业务请求收口到各 feature 的 `queries.ts`，统一走 `src/api/` 客户端并复用同源 `HttpOnly` Cookie；严禁将访问密钥存入 `localStorage`。
- 服务端数据与游标分页交给 TanStack Query，筛选与选中态尽量保留在 URL Search Params。

## 工具链、契约与视觉规范

- 浏览器源码与构建目标为 `ES2026`，面向现代浏览器，不自动补齐 polyfill。
- 应用使用 TypeScript 7；`web/tools/openapi` 单独使用生成器所需的 TypeScript 5，不要强行合并版本。
- `src/api/schema.d.ts` 由根目录 `make web-api` 从 `docs/openapi.json` 生成，禁止手改。
- 语义化颜色、字体与圆角变量集中在 [src/index.css](src/index.css) 的 `@theme` 声明，业务组件禁止散落硬编码色值。
- 界面文案保持清晰、直白、面向使用者，不泄露内部字段名、表名或无关比喻，且忠实遵守“四层事实分开、不做掌握度评分”。
- 导出组件、Hook、类型与非直观模块使用简洁中文 JSDoc/TSDoc。

## 本地联调与验证

- 联调：先启动 `learningwiki web --listen 127.0.0.1:8766 --no-open`，再运行 `pnpm --dir web dev`（Vite 将 `/api`、`/auth`、`/docs`、`/openapi.json`、`/robots.txt` 代理至 `LEARNINGWIKI_API_TARGET`，默认 `http://127.0.0.1:8766`，保持同源 Cookie 与 Origin 校验一致）。
- 提交前端改动前在仓库根目录执行 `make web-check`。
- `make web-build` 会将 `web/dist` 同步到 `internal/webui/dist/`（被 `.gitignore` 忽略，仅留 `.gitkeep`），供单二进制嵌入。
- 浏览器冒烟测试：首次在根目录安装 Chromium：`pnpm --dir web exec playwright install chromium --only-shell`，随后跑 `make web-e2e`（每例独立临时库）。
