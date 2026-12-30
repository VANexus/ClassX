# DESIGN.md

UI 硬规则。违反任意一条，门禁直接阻断或评审直接拒绝。完整令牌与组件清单见 [docs/architecture/frontend-design-system.md](docs/architecture/frontend-design-system.md)，文案见 [docs/architecture/copy-style.md](docs/architecture/copy-style.md)，存量页面分批迁移清单见 [docs/guides/frontend-migration-todo.md](docs/guides/frontend-migration-todo.md)。

## 视觉基线

- **Vercel / Geist 冷中性灰**：纯中性灰阶、黑白反相单强调、1px 描边、控件 6px 圆角（`--radius-md`）。
- 彻底废弃旧「日夜湖景与磨砂玻璃」壁纸、`backdrop-filter` 与散落 `.module.css`。
- **一个视图只保留一个高对比主操作**（`Button variant="primary"`）。状态色（ok / info / warn / danger / idle）只表达状态，不做装饰。

## 唯一实现源

- 组件一律从 `@socl-x/design-system` 导入。业务页禁止直引 `radix-ui` / `@radix-ui/*` / `ui/*`，禁止另建第二套按钮、标签页、下拉、开关或弹层。
- 新组件先进 `packages/design-system`；只有跨页面复用价值明确时才提升，不为单页新建抽象。
- 样式只用 Tailwind v4 工具类与 `packages/design-system/src/tokens.css` 语义令牌。禁止新增任何 `.css` 或 `.module.css` 文件。

## 视觉常量

- **颜色**：只用 `var(--...)`。禁止 hex（`#...`）、`rgb()`、`hsl()` 与 Tailwind 调色板色（`bg-blue-500` 等）。
- **字号**：只用六档：`text-meta`（12px）/ `text-dense`（13px）/ `text-body`（14px）/ `text-subtitle`（16px）/ `text-title`（20px）/ `text-display`（30px）。禁止 `text-[13px]` 等任意值。
- **层级与圆角**：间距、圆角、阴影、z-index 只用已声明令牌（`--z-sticky` / `--z-overlay` / `--z-modal` / `--z-toast`）。禁止 `z-[999]` 等任意值。
- **字体**：正文使用 `geist` 本地字体（`--font-geist-sans`），倒计时、课表节次、余量、编号与日志使用等宽字体（`--font-geist-mono` + `tabular-nums`）。

## 响应式与容器布局

- **容器查询优先**：业务组件尽量用 `@container`（`@md`–`@5xl`）响应所在容器实宽；视口断点只用于顶层导航壳层与全局弹层。
- **零横向挤压与矮窗保护**：布局只用 `h-dvh` / `min-h-dvh` / `h-full` + `min-h-0` / `min-w-0`，禁止 `h-screen`。
- **移动端导航**：窄屏保持顶部品牌/外观/账户简洁清晰，底部预留安全区空间（`env(safe-area-inset-bottom)`）。

## 交互与无障碍

- 焦点必须可见；禁止裸 `outline-none`。
- 键盘行为交给 Radix（Esc、方向键、焦点陷阱）。禁止手写 `tabindex` 管理焦点陷阱。
- 折叠展开一律复用 `@socl-x/design-system` 的 `<Collapse>`，禁止手写 `grid-rows-[0fr/1fr]` 或无 `<Collapse>` 的 `aria-expanded`。
- 下拉选择一律复用 `@socl-x/design-system` 的 `<Select>`，禁止新增原生 `<select>`。
- 动效使用 CSS 过渡（`duration-[var(--dur-fast)]`）、`tw-animate-css` 或 `gsap`；禁止原生 `element.animate()`；必须尊重 `prefers-reduced-motion`。
- 空状态 = 一句现状 + 一个下一步操作。错误就地显示，格式为：机器码/状态 + 人话 + 下一步。

## SOCL-X 选课业务 UI 红线

- **严禁混淆状态**：必须清晰区分「已加入」（本地志愿草稿）与「教务已选」（上游课表确认）。
- **严禁推断成功**：不得用剩余名额、倒计时归零或「已提交」推断选课成功。
- **冲突可见且非纯色表达**：周课表冲突必须同时写明关联课程名称，避免只靠颜色区分。
- **数据来源透明**：个人课表或学业进度同步失败时，必须显式说明当前数据来源和冲突检查范围。
- **明暗双主题**：同时支持深色（`:root` 默认）与浅色（`html[data-theme="light"]`），两套都必须满足 WCAG 2.2 AA 对比度（由 `packages/design-system/src/contrast.test.ts` 锁死）。

## 改动流程

1. 先查能否复用 `@socl-x/design-system` 现有基元与令牌。
2. 需要新令牌或新基元时，先改 `packages/design-system`，跑 `pnpm test:ds`，再改业务页。
3. 迁移存量页面时，按 [docs/guides/frontend-migration-todo.md](docs/guides/frontend-migration-todo.md) 分批推进，并同步缩减 `tools/arch_check.mjs` 与 `biome.json` 中的白名单。
4. 提交前必须通过 `pnpm gates`（`.husky/pre-commit` 会自动执行）。
