# 前端存量代码迁移待办清单（Agent 执行手册）

本文档登记所有**当前冻结在 `tools/arch_check.mjs` 与 `biome.json` 白名单中**的历史遗留项。

- **规则**：白名单只减不增。每次完成一个批次，必须在同一提交中删除对应的豁免条目，并跑通 `pnpm gates` 与双构建（`pnpm build` + `NEXT_PUBLIC_BASE_PATH=/ClassX pnpm build`）。
- **现状基线**：全仓 `.html` = **0**；`packages/design-system` 已升级为 `@socl-x/design-system`（Next.js 16 RSC 兼容）；`app/globals.css` 已切换至 Geist 令牌单源。

---

## Batch 1：导航壳层、主题与认证入口

- **目标**：清除导航、登录、教务连接页的 `.module.css`、hex/rgb 字面量、手动折叠与相对 SVG 路径。
- **待处理文件**：
  - [ ] `components/NavShell.module.css`（上限 59L）→ 迁为 Tailwind v4 + Geist 令牌并删除。
  - [ ] `components/NavShell.tsx` → 清除 `LEGACY_HEX_ALLOWLIST` 与 `LEGACY_RGB_HSL_ALLOWLIST`。
  - [ ] `app/login/login.module.css`（上限 103L）→ 迁为 Tailwind v4 + Geist 令牌并删除（`.mark` 改用内联 SVG，避免 `/ClassX` 下相对路径失效）。
  - [ ] `app/login/LoginClient.tsx` → `aria-expanded` 改用 `<Collapse>`；从 `LEGACY_COLLAPSE_ALLOWLIST` 移除。
  - [ ] `app/connect/connect.module.css`（上限 161L）→ 迁为 Tailwind v4 + Geist 令牌并删除。
  - [ ] `app/connect/ConnectClient.tsx` → `aria-expanded` 改用 `<Collapse>`；从 `LEGACY_COLLAPSE_ALLOWLIST` 移除。
- **注意**：`LoginClient.tsx` 与 `ConnectClient.tsx` 的验证码 base64 `<img>` 暂保留在 `IMG_ALLOWLIST`，或确认 `next/image` `unoptimized` 适配后再移除。
- **验收**：`pnpm gates` 通过；上述 3 个 `.module.css` 与对应豁免项已从 `tools/arch_check.mjs` 删除。

## Batch 2：选课工作台与周课表

- **目标**：拆分超 600 行的 `CoursesClient.tsx`，消除工作台相关 `.module.css`、原生 `<select>` 与手动折叠。
- **待处理文件**：
  - [ ] `app/courses/courses.module.css`（上限 341L）→ 迁为 Tailwind v4 + Geist 令牌并删除。
  - [ ] `app/courses/CoursesClient.tsx`（上限 825L）→ 拆分出独立子组件，使其 ≤ 600 行（建议 ≤ 400 行）；从 `LEGACY_MAX_LINES_ALLOWLIST` 移除。
  - [ ] `app/courses/CourseFilters.tsx` → 原生 `<select>` 改用 `<Select>`，折叠改用 `<Collapse>`；从 `LEGACY_SELECT_ALLOWLIST` 与 `LEGACY_COLLAPSE_ALLOWLIST` 移除。
  - [ ] `components/VolunteerWorkbench.module.css`（上限 105L）→ 迁为 Tailwind v4 + Geist 令牌并删除。
  - [ ] `components/WeeklyTimetable.module.css`（上限 84L）→ 迁为 Tailwind v4 + Geist 令牌并删除。
  - [ ] `components/SmartRecommenderPanel.tsx` → 原生 `<select>` 改用 `<Select>`；从 `LEGACY_SELECT_ALLOWLIST` 移除。
- **验收**：`pnpm gates` 通过；工作台桌面端与窄屏渲染正常，冲突信息仍包含文字课程名；上述 3 个 `.module.css` 与对应豁免项已删除。

## Batch 3：任务中心、培养方案与口碑详情

- **目标**：消除 `terminal.module.css`、`plan.module.css`、`reputation.module.css` 及直引 `@radix-ui/*`。
- **待处理文件**：
  - [ ] `app/terminal.module.css`（上限 425L）→ 迁为 Tailwind v4 + Geist 令牌并删除；`app/JobsDashboardClient.tsx`（目前 579L，建议顺便拆至 ≤ 400L）。
  - [ ] `app/plan/plan.module.css`（上限 269L）→ 迁为 Tailwind v4 + Geist 令牌并删除。
  - [ ] `app/plan/PlanClient.tsx` → `@radix-ui/react-tabs` 改用 `@socl-x/design-system` `<Tabs>`；原生 `<select>` 改用 `<Select>`；从 `biome.json`、`LEGACY_RADIX_ALLOWLIST`、`LEGACY_SELECT_ALLOWLIST` 移除。
  - [ ] `components/reputation.module.css`（上限 193L）→ 迁为 Tailwind v4 + Geist 令牌并删除。
  - [ ] `components/ReputationModalShell.tsx` → `@radix-ui/react-dialog` 改用 `@socl-x/design-system` `<Dialog>`；从 `biome.json`、`LEGACY_RADIX_ALLOWLIST` 移除。
  - [ ] `components/ConfirmReasonDialog.tsx` → `@radix-ui/react-dialog` 改用 `<Dialog>`，清除 `rgb()`；从 `biome.json`、`LEGACY_RADIX_ALLOWLIST`、`LEGACY_RGB_HSL_ALLOWLIST` 移除。
- **验收**：`pnpm gates` 通过；上述 3 个 `.module.css` 与对应豁免项已删除。

## Batch 4：管理后台（`/admin/*`）

- **目标**：消除 `admin.module.css`，拆分超 600 行的 `ReputationCmsClient.tsx`，清零全部 `@radix-ui/*`、原生 `<select>` 与 `rgb()`。
- **待处理文件**：
  - [ ] `app/admin/admin.module.css`（上限 257L）→ 迁为 Tailwind v4 + Geist 令牌并删除。
  - [ ] `app/admin/reputation/ReputationCmsClient.tsx`（上限 892L）→ 拆分列表/筛选/编辑弹窗至 ≤ 600 行；替换 `@radix-ui/react-dialog`、`@radix-ui/react-tabs`、原生 `<select>`、`rgb()`；从全部 allowlist 与 `biome.json` 移除。
  - [ ] `app/admin/jobs/JobsAdminClient.tsx` → 替换 `@radix-ui/react-dialog`、原生 `<select>`、`rgb()`。
  - [ ] `app/admin/users/UsersClient.tsx` → 替换 `@radix-ui/react-dialog`、原生 `<select>`、`rgb()`。
  - [ ] `app/admin/schedule/ScheduleClient.tsx` → 替换原生 `<select>`、`rgb()`。
  - [ ] `app/admin/aliases/AliasesClient.tsx` → 替换原生 `<select>`。
  - [ ] `app/admin/audit/AuditClient.tsx` → 替换原生 `<select>`。
- **验收**：`pnpm gates` 通过；`LEGACY_CSS_MODULES_MAX_LINES`、`LEGACY_MAX_LINES_ALLOWLIST`、`LEGACY_RADIX_ALLOWLIST`、`LEGACY_SELECT_ALLOWLIST`、`LEGACY_RGB_HSL_ALLOWLIST`、`LEGACY_HEX_ALLOWLIST`、`LEGACY_COLLAPSE_ALLOWLIST` 全部清零。

## Batch 5：收尾清理与全仓 Biome 严格格式化

- [ ] 移除 `app/globals.css` 中的 legacy 变量别名（`--accent-soft`、`--control`、`--glass-edge`、`--hover`、`--nav-glass`、`--primary-fg`、`--segmented`、`--shadow`）与遗留兼容类（`.glass-panel`、`.btn`、`.segmented`、`.notice`、`.appearance`）。
- [ ] 移除 `package.json` 根依赖中已不再需要的 `@radix-ui/react-dialog`、`@radix-ui/react-tabs`。
- [ ] 清理 `lib/server/data.ts` 中 Knip 报告的未用导出 `getPersonalTimetableServer`，移除 `knip.json` 中的 `ignoreIssues`。
- [ ] 将 `package.json` 中 `check:biome` 切换为全仓 `biome check .` 并修复全部历史格式/a11y 告警。
- [ ] 删除 `tools/arch_check.mjs` 中全部已清空的 `LEGACY_*` 白名单常量，保留永久硬门禁。
