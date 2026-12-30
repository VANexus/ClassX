# 文档索引

根目录 [AGENTS.md](../AGENTS.md) 是面向 AI Agent 的唯一强制入口。本页只负责导航。

## 规范与治理

| 你的目的 | 去看 |
| --- | --- |
| Agent 开工前强制规则与技术栈台账 | [AGENTS.md](../AGENTS.md) |
| UI 硬规则（Geist 基线 + 业务红线） | [DESIGN.md](../DESIGN.md) |
| 全仓领域术语词典 | [CONTEXT.md](../CONTEXT.md) |
| Geist 令牌、字阶与 `@socl-x/design-system` | [frontend-design-system.md](architecture/frontend-design-system.md) |
| 面向学生的界面文案与术语禁令 | [copy-style.md](architecture/copy-style.md) |
| Next.js 16 App Router 最佳实践 | [nextjs-best-practices.md](architecture/nextjs-best-practices.md) |
| 存量页面 / `.module.css` 分批迁移待办 | [frontend-migration-todo.md](guides/frontend-migration-todo.md) |

## 架构决策记录（ADR）

- [ADR-0001：三层数据存储与 Outbox](adr/ADR-0001-three-tier-datastore-and-outbox.md)
- [ADR-0002：纯 Rust 引擎与 UDS v3](adr/ADR-0002-pure-rust-engine-uds-v3.md)
- [ADR-0003：教务验证身份与 Fail-Closed 配置](adr/ADR-0003-jwxt-verified-identity-and-fail-closed-config.md)
- [ADR-0004：Quint / Apalache / TLC / ITF 形式化验证](adr/ADR-0004-formal-verification-quint-apalache-tlc-itf.md)

## 业务与协议文档

- [自动验证码登录](AUTO_CAPTCHA_LOGIN.md)
- [学分策略](CREDIT_STRATEGY.md)
- [第四轮开抢时间与校时](ROUND4_SCHEDULE.md)
- [SaaS 设计](SAAS_DESIGN.md)
- [提交协议复核](SOCL_X_PROTOCOL_REVIEW.md)
