# 前端设计与交互规范（Geist 基线）

- 状态：生效。改动 UI 前先读本页与 [DESIGN.md](../../DESIGN.md)。新组件先进 `packages/design-system`，不在业务页另起一套。

## 1. 定位

SOCL-X 是**高频操作界面**（Operate），不是展示页。核心目标是让学生在选课窗口期零误解地看清开抢时间、志愿顺序、冲突来源和任务状态。

- 视觉基线：**Vercel / Geist**（迁自 CBR-MAW）。纯中性冷灰、黑白反相单强调、1px 描边、控件 6px 圆角（`--radius-md`）。
- 密度让位于可读性：正文 14px、密集区 13px、元信息 12px；全站不再出现小于 12px 的文字。
- 一个视图只保留一个高对比主操作。状态色只表达状态，不做装饰。

## 2. 令牌真源

真源：`packages/design-system/src/tokens.css`（通过 `app/globals.css` 全局导入）。业务代码只用 `var(--...)`，不写 hex / `rgb()` / `hsl()` / Tailwind 调色板色。

| 类别 | 令牌 | 用法 |
| --- | --- | --- |
| 表面 | `--surface-sunken / base / elevated / inset / overlay / scrim` | 窗口底 / 内容面 / 浮起与 hover / 凹陷输入区 / 弹层 / 遮罩 |
| 描边 | `--border-subtle / default / strong` | 分区 / 控件 / 强调边界 |
| 文字 | `--text-primary / secondary / tertiary` | 正文 / 次要 / 元信息 |
| 主操作 | `--accent-primary / --accent-ink / --accent-hover` | 反相实心按钮，全站唯一强调 |
| 状态 | `--{ok,info,warn,danger,idle}-{solid,ink,tint,border}` | solid 给点/线/图标；ink 给文字；tint/border 给底与描边 |
| 阴影 | `--shadow-e1 / e2 / e3` | 浮起卡 / 弹层 / 模态 |
| 动效 | `--ease-out`、`--dur-fast 140ms / base 180ms / slow 260ms / reveal 320ms` | 反馈 ≤ 180ms；尊重 `prefers-reduced-motion` |
| 层级 | `--z-sticky 10 / overlay 40 / modal 50 / toast 60` | 禁止任意 z-index |
| 圆角 | `--radius-sm 4px / md 6px / lg 8px / xl 12px` | 控件默认 `md` |

### 六档字阶

通过 Tailwind v4 `@theme inline` 暴露，配合 `packages/design-system/src/cn.ts` 中的 `extendTailwindMerge` 防止与文字色类冲突：

| 类名 | 字号 | 行高 | 适用场景 |
| --- | --- | --- | --- |
| `text-meta` | 12px | 1.5 | 元信息、时间戳、标签 |
| `text-dense` | 13px | 1.55 | 表格、筛选项、密集卡片 |
| `text-body` | 14px | 1.6 | 正文、表单、默认按钮 |
| `text-subtitle` | 16px | 1.5 | 区块标题 |
| `text-title` | 20px | 1.35 | 页面标题 |
| `text-display` | 30px | 1.2 | 登录/引导页大标题 |

字体栈：正文由 `geist/font/sans` 注入 `--font-geist-sans`，等宽数字/编号/倒计时/日志由 `geist/font/mono` 注入 `--font-geist-mono`（配合 `tabular-nums`）。

## 3. 组件词汇（`@socl-x/design-system`）

全部从 `@socl-x/design-system` 导入，业务页禁止直引 `radix-ui` / `@radix-ui/*` 或 `ui/*`。

| 场景 | 组件 | RSC 边界 |
| --- | --- | --- |
| 通用工具 | `cn`、`VIZ_PALETTE_DARK`、`VIZ_PALETTE_LIGHT` | Server / Client 均可 |
| 容器与展示 | `Surface`、`Collapse`、`PageHeader`、`Metric`、`EmptyState` | Server / Client 均可 |
| 数据表基础 | `Table`、`TableHeader`、`TableBody`、`TableRow`、`TableHead`、`TableCell` | Server / Client 均可 |
| 交互操作与反馈 | `Button`、`Spinner`、`IconButton`、`Badge`、`StatusDot`、`Alert`、`Skeleton`、`Divider`、`Kbd` | `"use client"` |
| 表单 | `Field`、`SelectField`、`Textarea`、`Checkbox`、`Label`、`Switch` | `"use client"` |
| 下拉选择 | `Select`（Radix） | `"use client"` |
| 导航与分段 | `Tabs` / `TabsList` / `TabsTrigger` / `TabsPanel`、`SegmentedControl` | `"use client"` |
| 浮层与提示 | `Dialog`、`Sheet`、`Popover`、`DropdownMenu`、`ContextMenu`、`HoverCard`、`Tooltip`、`Toaster` | `"use client"` |
| 增强数据 | `DataTable`（`@tanstack/react-table`）、`VirtualList`（`@tanstack/react-virtual`） | `"use client"` |

## 4. Tailwind v4 扫描与 CSS 单源

`app/globals.css` 显式声明：

```css
@import "tailwindcss";
@import "tw-animate-css";
@import "@socl-x/design-system/tokens.css";
@source "../packages/design-system/src/**/*.{ts,tsx}";
```

若缺失 `@source`，`packages/design-system` 内部使用的 Tailwind 工具类将不会生成 CSS，导致组件静默失效。

全仓仅允许两个永久 CSS 文件：`app/globals.css` 和 `packages/design-system/src/tokens.css`。存量 10 个 `*.module.css` 已冻结，迁完即删，清单见 [frontend-migration-todo.md](../guides/frontend-migration-todo.md)。

## 5. 无障碍与对比度

- 主题切换支持深色（默认 `:root`）与浅色（`html[data-theme="light"]`），首屏防闪烁脚本位于 `app/layout.tsx`。
- 所有正文、次要文字、弱文字与语义色在各表面均须满足 WCAG 2.2 AA（≥ 4.5:1），由 `packages/design-system/src/contrast.test.ts` 自动化锁定。
- 修改 `tokens.css` 任意颜色值时必须同步更新 `contrast.test.ts` 并通过 `pnpm test:ds`。
