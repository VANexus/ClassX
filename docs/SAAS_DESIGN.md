# SOCL-X SaaS 架构设计

## 目标

为多学生提供隔离、可恢复、可验证的选课执行服务：每个学生仅通过已核验的教务身份绑定账号、独立观察课程余量、编排定时或捡漏志愿任务，并保留完整提交与对账审计记录。

## 组件与边界

- **Next.js 16.5.3 控制台（`app/`）**：`AppSessionProvider` 统一维护会话与单条 `Last-Event-ID` SSE；提供登录、教务连接、课程检索/学分估算/志愿编排、任务中心与管理中心。
- **Go 1.27 控制面（`cmd/socl-control/`、`internal/`）**：身份鉴权（fail-closed 生产配置）、单飞会话协调器、轮次检测、OMS 状态机、UDS `/v3` 客户端与异步归档投递。
- **纯 Rust `/v3` 执行引擎（`engine/`）**：无数据库/Redis/Mongo 依赖，经 `0600` Unix Domain Socket 接收 `ExecutionRun`，负责 HTTP `Date` 校时、预热连接池、波次表单提交、单调 `seq` 无损事件流、取消墓碑与 `ack` 清理。
- **PostgreSQL 17**：唯一 ACID 事实源（`users`、`jwxt_accounts`、`sessions`、`jobs`、`job_targets`、`attempts`、`job_events`、`global_settings`、`courses`、`archive_outbox`）。
- **Redis 7.4**：Streams SSE 事件流、一次性 `GETDEL` 验证码 nonce、接口限流、校时缓存与踢下线 Pub/Sub。
- **MongoDB 7**：异步解耦归档库（任务卷宗 `job_audit_archives`、余量观测 `seat_observations`、目录快照 `catalog_snapshots`），仅通过 PG `archive_outbox` 写入，异常时自动降级。

## 身份与安全

- 仅接受通过 `FetchStudentProfile(cookie)` 验证的真实学号登录，移除未验证本地注册。
- 教务凭据与会话使用 HKDF-SHA256 派生密钥加密存储（`v2:` 前缀）；会话 Token 仅存储 SHA-256 哈希。
- 非 `development` 环境强制要求 `APP_SECRET_KEY` 与 `ADMIN_USERNAMES`，缺失即拒绝启动。
- 全员轮次探测仅借用活跃管理员会话；所有任务接口严格校验 `user_id` 归属。

## 任务状态机与关键不变量

核心状态：`draft -> armed -> running_preflight -> running_dispatched -> reconciling -> succeeded | partial | failed | cancelled -> archived`。

1. **派发前落栅栏**：先写 `dispatched_at` 与 `running_dispatched`，再调用引擎 `/v3/jobs/execute`，每个 `run_id` 最多派发一次。
2. **部分成功永不被覆盖**：即使取消、熔断、预检失败或重启孤儿恢复（含持续捡漏重武装后），只要存在已成功志愿组，状态必须结算为 `partial` 或 `succeeded`。
3. **不自动重放 POST**：重启恢复时，未派发孤儿转为 `failed`（有已成功组则 `partial`）；已派发孤儿仅重连 `/v3` 事件流或做只读课表对账。
4. **分级对账**：`exact_class_id`（精确教学班）→ `fallback_course_schedule`（课程/教师/时间降级确认）→ `unconfirmed`（需人工核对，涵盖 `filled`、`duplicate`、`transport_error`、`invalid_response`、`busy`、`conflict_or_error`）。
5. **归档代替删除**：已派发、已有 `run_id`、已有 `attempts` 或已成功目标的任务仅允许 `archived`，禁止物理删除。
6. **冲突替补显式授权**：默认仅在满员（`full`）时切换同组备选；冲突替补需任务显式启用 `fallbackOnConflict`。

## 形式化验证闭环

`specs/quint/` 维护 4 份规约：`job_lifecycle.qnt`、`executor_ipc.qnt`、`round_clock_session.qnt`、`auth_tenant.qnt`。

验证流水线（`scripts/verify-formal.sh`）：
1. `quint typecheck` 与 `quint test` 单元测试。
2. `quint run --backend rust` 随机模拟。
3. `quint compile --target tlaplus` 生成 `specs/tla/*.tla`。
4. `quint verify --backend apalache` 符号有界模型检查。
5. TLC（`tla2tools.jar`）强/弱公平性（`WF_vars` / `SF_vars`）活性与安全性穷举检查。
6. 确定性 ITF 轨迹导出并由 Go (`internal/conformance`) 与 Rust (`engine/tests/itf_conformance.rs`) 回放校验。

## 运维与回滚

- 全栈容器部署：`tools/deploy-docker.sh`（带 `flock`、`:rollback` 镜像标签、`/api/readyz` 与 `/api/engine/health` JSON 校验及 401 鉴权检查）。
- 分路台前端部署：`tools/deploy-classx.sh`（保留 `/ClassX` 前缀、单版本静态资源迁移、自动清理旧版本至最近 3 版与回滚健康校验）。
- 全量门禁：`scripts/verify-all.sh`。
