# socl-x QUANT

SOCL-X 是面向广东财经大学的低延迟选课控制台与自动化执行系统，由 **Next.js 16.5.3 前端**、**Go 1.27 控制面**、**纯 Rust `/v3` 执行引擎** 和三层数据栈（**PostgreSQL 17 + Redis 7.4 + MongoDB 7**）组成。

## 分路台入口

- [任务中心](http://172.18.88.5/ClassX)
- [登录页](http://172.18.88.5/ClassX/login)
- [选课工作台](http://172.18.88.5/ClassX/courses)

分路台保留大小写敏感的 `/ClassX` 前缀并转发至本机 `127.0.0.1:13100`。构建时需指定 `NEXT_PUBLIC_BASE_PATH=/ClassX`。

- [领域词典](CONTEXT.md)
- [选课轮次、批次检测与校时](docs/ROUND4_SCHEDULE.md)
- [提交协议复核、模拟测试与未验证项](docs/SOCL_X_PROTOCOL_REVIEW.md)
- [SaaS 架构设计](docs/SAAS_DESIGN.md)

## 架构概览

- **Rust 执行引擎（`engine/`）**：零数据库/缓存依赖，通过本地 Unix Domain Socket（`/run/socl-engine/socl-engine.sock`，权限 `0600`）提供 `/v3` 协议。负责 HTTP `Date` 校时、预热连接池、波次表单提交、单调 `seq` 无损事件流、取消墓碑（tombstone）与 `ack` 清理。
- **Go 1.27 控制面与 OMS（`cmd/socl-control/`、`internal/`）**：
  - **PostgreSQL 17**：唯一 ACID 事实源（账号、HKDF-SHA256 加密凭据、任务状态机、`attempts`、`job_events`、`archive_outbox`）。
  - **Redis 7.4**：Streams `Last-Event-ID` 可断线续传 SSE、一次性验证码 nonce、限流、校时缓存与踢下线 Pub/Sub。
  - **MongoDB 7**：异步解耦归档层（任务卷宗、余量观测历史、课程目录快照），由 PG `archive_outbox` 投递；不可用时核心选课流程自动降级保持可用。
  - **身份模型**：纯教务实名验证登录（以 `FetchStudentProfile(cookie)` 返回学号绑定为准），生产环境强制校验 `APP_SECRET_KEY` 与 `ADMIN_USERNAMES`（fail-closed）。
- **Next.js 16.5.3 前端（`app/`）**：`AppSessionProvider` 单连接共享状态与 SSE；支持志愿编排、草稿编辑、学分估算、连续/单次捡漏策略、冲突替补开关、教务时钟偏移倒计时、归档卷宗与管理中心就绪度监控。

## 启动与发布

Docker Compose 三层栈：

```bash
cp .env.example .env   # 填写 POSTGRES_PASSWORD / REDIS_PASSWORD / MONGO_ROOT_PASSWORD / APP_SECRET_KEY / ADMIN_USERNAMES
bash tools/deploy-docker.sh
```

仅更新分路台前端（保留上一版回退，校验 `/api/readyz` 与 `/api/engine/health`）：

```bash
bash tools/deploy-classx.sh
```

## 验证门禁

```bash
bash scripts/verify-formal.sh   # Quint typecheck / test / Rust sim / TLA+ compile / Apalache / TLC fairness / ITF export
bash scripts/verify-all.sh      # 全量门禁：形式化 + Rust + Go -race + Python + Node + Next.js 双构建 + Docker 集成测试
```

单跑各层：

```bash
CARGO_TARGET_DIR=/mnt/rec/.cargo-target-socl-x cargo test --locked --manifest-path engine/Cargo.toml
go test -race -count=1 ./...
python3 -m unittest discover -s tools/time-sync
node --test tests/schedule.test.mjs
pnpm typecheck && pnpm lint && pnpm build
```

## 边界说明

- 教务登录验证码走现有 `PortalClient` 接口，系统不做验证码识别绕过或修改。
- 校园网直连：Go 与 Rust 均显式禁用 `HTTP_PROXY` / `HTTPS_PROXY`。
- 共享课程目录为空时，管理员可通过 `/api/courses/import-sample` 导入 `recon/courses-all.csv` 样本用于离线联调；样本数据不能证明当前批次可选。
