# Next.js 16 App Router 最佳实践

适用版本：`next@16.5.3`、`react@19.3.1`、`tailwindcss@4.3.3`（Turbopack）。API 行为以 `node_modules/next/dist/docs/` 为准。

## 1. Server Components 优先与严格边界

- `app/**/page.tsx` 与 `app/**/layout.tsx` **必须保持 Server Component**（禁止顶部 `"use client"`），由 `tools/arch_check.mjs` 强制阻断。
- `"use client"` 下沉到真正需要事件、Hooks、拖拽或 Radix 浮层的最小叶子组件（`*Client.tsx`）。
- `"use client"` 文件严禁导入 `lib/server/*`（`tools/arch_check.mjs` 阻断）。
- `lib/server/*` 下所有模块顶部必须声明 `import "server-only";`（`tools/arch_check.mjs` 阻断）。

## 2. 单源环境变量

- **客户端公开变量**统一在 [lib/env.ts](../../lib/env.ts) 用 Zod v4 校验导出，并且**必须使用静态属性读取** `process.env.NEXT_PUBLIC_BASE_PATH`（确保 Turbopack 能正确内联到浏览器产物中，禁止动态解构 `process.env`）。
- **服务端私有变量**统一在 [lib/server/env.ts](../../lib/server/env.ts)（带 `import "server-only"`）用 Zod v4 校验导出。
- 业务代码禁止直接读取 `process.env` 或 `import.meta.env`（`tools/arch_check.mjs` 阻断）。

## 3. `basePath: "/ClassX"` 路径安全

- 生产环境通过 `NEXT_PUBLIC_BASE_PATH=/ClassX` 挂载在 `/ClassX`（区分大小写）。
- `next/link` 与 `useRouter` 会自动附加 `basePath`；但**浏览器 `fetch()` 不会**，所有客户端请求必须经过 `lib/api.ts` 的 `apiUrl()` / `apiFetch()`。
- CSS 中禁止写相对图片路径（如 `url("../icon.svg")`），避免 `/ClassX` 前缀下资源 404；图标统一用 SVG 组件或 `lucide-react`。
- 每次改动前端路由、资源或构建配置后必须通过**双构建**：`pnpm build` 与 `NEXT_PUBLIC_BASE_PATH=/ClassX pnpm build`。

## 4. `cacheComponents` 与流式加载

- 项目已启用 `cacheComponents: true` 与 `partialPrefetching: true`。
- 依赖动态数据（`cookies()`、`headers()`、`searchParams` 或实时 `fetch`）的组件须包裹在 `<Suspense fallback={...}>` 内，骨架占位复用 `@socl-x/design-system` 的 `<Skeleton>`。
- 服务端向 Go 控制面发起的实时请求显式设置 `cache: "no-store"`。

## 5. Server Actions 与数据校验

- 变更操作（登录、任务、志愿、后台管理）集中在 `app/actions/*.ts`。
- 所有外部入参在 Action 顶部用 Zod v4 校验；返回结构化结果/错误信息，不吞异常。
- 禁止在客户端直接暴露内部 Go / Rust 服务地址。

## 6. 字体、样式与静态资源

- **字体**：使用 Vercel 官方 `geist` 包（底层 `next/font/local`），在 `app/layout.tsx` 挂载 `GeistSans.variable` / `GeistMono.variable`。离线 Docker 构建零外网依赖。
- **样式**：全局仅允许 `app/globals.css` 与 `packages/design-system/src/tokens.css` 两个 CSS 真源；全面使用 Tailwind v4 + Geist `var(--...)` 令牌；严禁新增 `.css` / `.module.css`。
- **图片**：除允许白名单内的 base64 验证码图外，禁止裸 `<img>`，统一使用 `next/image`。
- **HTML**：全仓零 `.html` 文件；禁止在前端存放或渲染静态 `.html` 模板。

## 7. 会话门卫（`proxy.ts`）

- Next.js 16 路由级会话门卫位于根目录 `proxy.ts`（注意：不要在 `proxy.ts` 仅凭 Cookie 存在就把 `/login` 重定向到 `/`，避免过期 Cookie 死循环；真正校验在服务端页面中完成）。
- 发布部署时必须保证 `docker/Dockerfile.web` 与 `tools/deploy-classx.sh` 同步拷贝 `packages/` 与 `proxy.ts`。
