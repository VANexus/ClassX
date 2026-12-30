# ADR-0001: Three-Tier Datastore Split and Transactional Outbox

- **Status**: Accepted
- **Date**: 2026-12-29

## Context

The previous control plane persisted all state in a single SQLite file with `MaxOpenConns(1)`, held SSE telemetry in an unbuffered-replay 64-slot in-memory channel, and wrote unused `courses` / `course_observations` tables synchronously on the scheduling loop. Concurrent claims, SSE reconnection, and audit growth competed on one write lock.

## Decision

Split persistence by durability and latency role:

1. **PostgreSQL 18** is the sole ACID source of truth for `users`, `sessions`, `invite_codes`, `jwxt_accounts`, `global_settings`, `global_courses`, `user_academic_prefs`, `jobs`, `job_targets`, `attempts`, `job_events`, and `archive_outbox`. Row-level locking (`SELECT ... FOR UPDATE SKIP LOCKED`), `CHECK` constraints, and unique indexes enforce state transitions and at-most-once dispatch.
2. **Redis 8** handles volatile coordination only: per-user `Streams` (`XADD`/`XREAD` with `Last-Event-ID`) for resumable SSE, single-use `GETDEL` captcha session nonces, rate limits, refresh cooldowns, shared clock calibration cache, and kick PubSub fanout. Redis never holds authoritative submission state.
3. **MongoDB 8** (`--wiredTigerCacheSizeGB 0.5`) stores decoupled read-heavy document archives and intelligence caches: `job_audit_archives`, `seat_observations`, `catalog_snapshots`, AES-256-GCM encrypted reputation collections (`reputation_entries`, `reputation_aliases`, `reputation_audit_logs`), content-addressed `curriculum_templates`, `user_curriculum_bindings`, and immutable `academic_progress_snapshots`. Archive writes flow strictly through PostgreSQL's `archive_outbox` drained by an async background worker with backoff.

## Consequences

- T=0 commit hot path touches only PostgreSQL (and Rust UDS); Redis or MongoDB outages never cause lost dispatch fences or duplicate POSTs.
- `/readyz` marks MongoDB outages as `degraded` without blocking scheduling, while PostgreSQL, Redis, and `socl-engine` determine hard readiness.
- Container memory budgets must cap MongoDB WiredTiger cache and Redis `maxmemory`.
