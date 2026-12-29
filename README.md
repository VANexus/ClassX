# socl-x QUANT

## 分路台入口

SOCL-X 使用 [任务中心](http://172.18.88.5/ClassX)、[登录页](http://172.18.88.5/ClassX/login) 和 [选课工作台](http://172.18.88.5/ClassX/courses)。在校内网可通过 [分路台](http://172.18.88.5/ClassX) 访问。分路台保留大小写敏感的 `/ClassX` 前缀，将请求转到本机 `127.0.0.1:13100` 的 `socl-classx.service`。浏览器直连此端口时也需带前缀。

在 Socl 服务器的项目根目录运行 `bash tools/deploy-classx.sh` 发布前端。脚本使用已安装的依赖，在独立目录构建并切换 `classx-current`，只重启 `socl-classx.service`，保留上一版供回退。构建时指定 `NEXT_PUBLIC_BASE_PATH=/ClassX`，API 直接转发至本机 Go 服务。开发时不设此前缀仍能在根路径运行。

[选课轮次、批次检测与校时](docs/ROUND4_SCHEDULE.md)

[提交协议复核、模拟测试与未验证项](docs/SOCL_X_PROTOCOL_REVIEW.md)

极低延迟、高鲁棒性的量化选课 SaaS 平台：

- **Rust 执行引擎（`engine/`）** 负责 HTTP Date 校时、定时 POST 表单提交、志愿组内顺序替补、组间并发限制与熔断。
- **Go 1.27 控制面与 OMS（`cmd/socl-control/`、`internal/`）**：多租户 SaaS 账号（Argon2id + HttpOnly Session + 可选邀请码）、AES-256-GCM 凭据库、SQLite WAL 持久化、教务双模式接入（学号密码+人工验证码 / `JSESSIONID` 导入）、后台心跳保活、中文课表位掩码冲突检测、定时开抢 + 余量捡漏（Order-Book Watch）、本地 Unix Socket 对接 Rust 引擎与 per-user SSE 遥测流。
- **Next.js 16.5.3 控制台（`app/`）** 提供登录、教务连接、志愿编排、任务监控和管理员页面。

## 启动方式

1. 启动 Rust 执行引擎：
```bash
cargo build --locked --release --manifest-path engine/Cargo.toml
ENGINE_SOCK=/tmp/socl-engine.sock ./engine/target/release/socl-engine
```

2. 启动 Go 1.27 控制面：
```bash
go build -o socl-control ./cmd/socl-control
APP_SECRET_KEY=<你的密钥> ENGINE_SOCK=/tmp/socl-engine.sock ./socl-control
```

3. 启动 Next.js 16.5.3 前端：
```bash
pnpm install
pnpm build && pnpm start
```

## 验证命令

```bash
cargo test --locked --manifest-path engine/Cargo.toml
cargo build --locked --release --manifest-path engine/Cargo.toml
go test -race ./...
pnpm typecheck && pnpm build
```

## 边界说明

- 教务验证码必须由用户本人填写，系统不做任何自动破解或绕过。
- 校园网直连：Go 与 Rust 均显式禁用 `HTTP_PROXY` / `HTTPS_PROXY`。
- 共享课程目录为空时，Go 可从 `recon/courses-all.csv` 加载样本。样本数据不能证明当前批次可选。
