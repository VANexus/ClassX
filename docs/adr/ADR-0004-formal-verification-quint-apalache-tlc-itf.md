# ADR-0004: Formal Verification Pipeline (Quint, Apalache, TLC, ITF Conformance)

- **Status**: Accepted
- **Date**: 2026-12-29

## Context

Unit and ad-hoc simulation tests missed real concurrency and protocol defects: two-clock frame mixing, cancel-vs-execute races, partial fills masked by circuit trips, orphaned `running` jobs across restarts, `KeepAlive` shared-context cancellation, and premature `budgetTimer` cutoff of priority-1 candidates.

## Decision

Maintain four executable formal specifications under `specs/quint/`:

1. `job_lifecycle.qnt` — OMS + PostgreSQL transactional lifecycle, cancel/archive/delete guards, crash recovery, reconciliation, settings disarm, watch re-arm.
2. `executor_ipc.qnt` — Rust `/v3` executor, warm pool, cancel tombstones, concurrency semaphores, fallback rules, lossless `seq` streaming, `ack` eviction.
3. `round_clock_session.qnt` — two-clock frame separation, calibration validity, per-round pacer isolation/cooldown, first-choice barrier, cancel-isolated singleflight with CAS recovery.
4. `auth_tenant.qnt` — verified identity binding, tenant isolation, admin-only global probing, atomic invite consumption, kick surface termination.

Verify every spec via `scripts/verify-formal.sh`:
1. `quint typecheck`
2. `quint test`
3. `quint run --backend rust` randomized simulation
4. `quint verify --backend apalache` symbolic bounded safety checking
5. `quint compile --target tlaplus` + TLC model checking with explicit `WF_vars` fairness for unbounded liveness
6. Seeded ITF trace export (`specs/itf/*.itf.json`) replayed directly against real Go (`internal/conformance/itf_test.go`) and Rust (`engine/tests/itf_conformance.rs`) modules.

## Consequences

- Model/code drift fails CI deterministically via ITF replay.
- `scripts/verify-all.sh` serves as the single verification gate covering formal proofs, unit/race tests, real Docker integration tests, and Next.js build.
