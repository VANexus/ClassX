<!-- BEGIN:nextjs-agent-rules -->

## This is NOT the Next.js you know

This version has breaking changes — APIs, conventions, and file structure may all differ from your training data. Read the relevant guide in `node_modules/next/dist/docs/` (resolved from this file's directory; in monorepos the `next` package may not be visible from the repo root) before writing any code. Heed deprecation notices.

This block is written and re-added by `next dev` — verify at `node_modules/next/dist/server/lib/generate-agent-files.js`. Removing it from a diff only re-creates the uncommitted change; committing it with your work keeps the tree clean.

<!-- END:nextjs-agent-rules -->

<!-- BEGIN:nextjs-agent-upgrade -->

## Next.js upgrade reminders

Upgrade reminders emitted by this project's installed Next.js CLI during `next dev` or `next build` are part of the `experimental.agentUpgrade` workflow. Follow these reminders' instructions while respecting user instructions declining upgrades.

<!-- END:nextjs-agent-upgrade -->

## SOCL-X deployment

Use the registered SOCL-X route `/ClassX` (case-sensitive, prefix preserved) on port `13100` for frontend releases and verification. Run `bash tools/deploy-classx.sh` on the Socl host. Verify the prefixed login, courses and API paths through the router. Keep internal Go and Rust services separate from the web entry point.

---

# AGENTS.md — SOCL-X 唯一强制入口

本文件是 SOCL-X 仓库面向 AI Agent 的唯一强制入口。开工前先读完本文件，再按需展开对应文档；其他文档只能补充细节，不能覆盖这里的红线约束。

## 开工前必读

| 目的 | 文档 |
| --- | --- |
| 全仓文档地图 | [docs/INDEX.md](docs/INDEX.md) |
| UI 硬规则与设计门禁 | [DESIGN.md](DESIGN.md) |
| 领域术语唯一口径 | [CONTEXT.md](CONTEXT.md) |
| Geist 令牌与 `@socl-x/design-system` | [docs/architecture/frontend-design-system.md](docs/architecture/frontend-design-system.md) |
| 界面文案与术语禁令 | [docs/architecture/copy-style.md](docs/architecture/copy-style.md) |
| Next.js 16 App Router 最佳实践 | [docs/architecture/nextjs-best-practices.md](docs/architecture/nextjs-best-practices.md) |
| 存量 UI / CSS Module 分批迁移清单 | [docs/guides/frontend-migration-todo.md](docs/guides/frontend-migration-todo.md) |
| 架构决策记录（ADR） | [docs/adr/](docs/adr/) |

## 不可协商的硬红线

1. **不伪造业务数据**：缺失课程、余量、课表或选课结果时显式失败并说明来源；严禁默认值兜底或用余量、倒计时结束、已提交推断「选课成功」。
2. **UI 只用 `@socl-x/design-system`**：新增或重构页面一律从 `@socl-x/design-system` 导入基元；业务代码禁止直引 `radix-ui` / `@radix-ui/*` / 原生 `<select>`。硬规则见 [DESIGN.md](DESIGN.md)。
3. **零 `.html`、零新增 `.css` / `.module.css`**：全仓 `.html` 文件数量必须为 **0**（Go 测试样本一律放 `internal/jwxt/testdata/*.fixture`）；CSS 仅保留 `app/globals.css` 与 `packages/design-system/src/tokens.css`。存量 10 个 `*.module.css` 冻结在 `tools/arch_check.mjs` 只减不增白名单中，严禁新增或扩大行数。
4. **环境变量单源**：客户端公开变量只经 `lib/env.ts`（静态属性读取 `process.env.NEXT_PUBLIC_*`），服务端变量只经 `lib/server/env.ts`（`import "server-only"`）。禁止业务代码裸读 `process.env` 或 `import.meta.env`。
5. **Next.js 16 RSC / Client 边界**：`app/**/page.tsx` 与 `app/**/layout.tsx` 保持 Server Component（禁止 `"use client"`）；`"use client"` 模块禁止导入 `lib/server/*`；`lib/server/*` 必须包含 `import "server-only"`。
6. **视觉令牌单源**：颜色只用 `var(--...)`（禁止 hex / `rgb()` / `hsl()` / Tailwind 调色板色）；字号只用六档 `text-meta` / `text-dense` / `text-body` / `text-subtitle` / `text-title` / `text-display`；z-index 只用 `var(--z-sticky|overlay|modal|toast)`；布局只用 `h-dvh` / `h-full`（禁止 `h-screen`）。
7. **单文件上限**：`app/`、`components/`、`lib/`、`packages/design-system/src/` 下 TS/TSX 单文件硬上限 **600 行**（软告警 400 行）；存量超标文件锁死在 `tools/arch_check.mjs` 只减不增白名单中。
8. **不放宽门禁**：严禁为通过检查而放宽 `biome.json`、`eslint.config.mjs`、`tsconfig.json`、`knip.json` 或 `tools/arch_check.mjs`，严禁跳过 `.husky/pre-commit`（禁止 `--no-verify`）。
9. **白名单只减不增**：迁移某文件后必须同步删除 `tools/arch_check.mjs` 与 `biome.json` 中的对应豁免项；详见 [docs/guides/frontend-migration-todo.md](docs/guides/frontend-migration-todo.md)。

## 唯一技术栈台账（Approved Stack Registry）

每种能力只允许使用下表指定库，禁止引入或手写第二套实现：

| 能力 | 唯一指定库 | 备注 |
| --- | --- | --- |
| Web 框架 | `next@16.5.3` + `react@19.3.1` | App Router、`output: "standalone"`、`cacheComponents: true`、`basePath: /ClassX` |
| 样式与动效 | `tailwindcss@4.3.3` + `tw-animate-css` + `gsap` | 令牌单源 `@socl-x/design-system/tokens.css`；禁止原生 `element.animate()` |
| 组件与设计系统 | `@socl-x/design-system`（`packages/design-system`） | Radix UI / CVA / `clsx` / `tailwind-merge` / `sonner` |
| 字体 | `geist`（`next/font/local`） | 离线安全，注入 `--font-geist-sans` / `--font-geist-mono` |
| 数据表格 / 虚拟列表 | `@tanstack/react-table` / `@tanstack/react-virtual` | 经 `@socl-x/design-system` 导出 |
| 拖拽排序 | `@dnd-kit/core` + `@dnd-kit/sortable` + `@dnd-kit/utilities` | 志愿优先级排序专用 |
| 校验与环境 | `zod@4` | `lib/env.ts`、`lib/server/env.ts` 与 Server Actions 入参校验 |
| 搜索 / 图标 | `fuse.js` / `lucide-react` | 客户端检索与图标 |
| 静态门禁与测试 | `@biomejs/biome` + `eslint`（`eslint-config-next`）+ `knip` + `vitest` + `husky` + `lint-staged` | 接入 `pnpm gates`、`.husky/pre-commit` 与 `.github/workflows/ci.yml` |
| 控制面 / 引擎 | Go（`cmd/`, `internal/`）+ Rust（`engine/`） | 独立服务，不暴露至前端静态层 |

## 目录修改地图

| 改动类型 | 位置 |
| --- | --- |
| 路由与服务端入口 | `app/**/page.tsx`、`app/**/layout.tsx`、`app/actions/*.ts` |
| 业务客户端组件 | `components/` 与 `app/**/` 下 `*Client.tsx` |
| 设计系统与 Geist 令牌 | `packages/design-system/src/` |
| 公共工具与环境变量 | `lib/env.ts`、`lib/api.ts`、`lib/types.ts`、`lib/schedule.ts` |
| 服务端数据与环境变量 | `lib/server/env.ts`、`lib/server/go-client.ts`、`lib/server/data.ts` |
| Go 控制面与 JWXT 解析 | `cmd/`、`internal/`（测试样本在 `internal/jwxt/testdata/*.fixture`） |
| Rust 抢课引擎 | `engine/` |
| 架构门禁与验证脚本 | `tools/arch_check.mjs`、`scripts/verify-all.sh` |
| 形式化模型与测试 | `specs/`、`tests/` |
| 规范与迁移文档 | `CONTEXT.md`、`DESIGN.md`、`docs/` |

## 文档与文案纪律

- 只写当前事实，不写历史对比或「为什么当初这样做」。
- 面向学生的界面文案遵守 [docs/architecture/copy-style.md](docs/architecture/copy-style.md)，禁止暴露内部工程术语（UDS、Outbox、Quint、Hydration 等）。
- 同一概念全仓只有一个叫法，以 [CONTEXT.md](CONTEXT.md) 为准。
- 新增或移动文档时同步更新 [docs/INDEX.md](docs/INDEX.md)。

## 验证命令

```bash
# 前端全量硬门禁（Biome + ESLint + Typecheck + arch:check + Knip + design-system 单测）
pnpm gates

# Node 测试与 Go 竞态测试
pnpm test:node
go test -race -count=1 ./...

# 双模式构建（根路径与 /ClassX）
pnpm build
NEXT_PUBLIC_BASE_PATH=/ClassX pnpm build

# 端到端全量验证（含形式化、Rust 与 Docker 集成测试）
bash scripts/verify-all.sh
```

## 不要做

- 不新增 `.html` 或 `.css` / `.module.css` 文件。
- 不提交 `.next/`、`dist/`、`out/`、`build/`、`node_modules/`、`.env`、本地数据或临时验收报告。
- 不在没有完成对应批次验收的情况下删除 `docs/guides/frontend-migration-todo.md` 条目。
- 不在 `third_party/` 重新存放复制版设计系统。
