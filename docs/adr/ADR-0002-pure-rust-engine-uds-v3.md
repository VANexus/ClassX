# ADR-0002: Pure Rust Execution Engine Behind `/v3` UDS Protocol

- **Status**: Accepted
- **Date**: 2026-12-29

## Context

In the `/v2` IPC protocol, `socl-engine` held jobs indefinitely in an unbounded `HashMap`, dropped events silently on `broadcast::channel(512)` lag, never closed SSE after `JobFinished`, lacked a cancel tombstone for cancel-before-execute races, lacked `flock` and `0600` socket permissions, and had no graceful `SIGTERM` drain.

## Decision

Keep `socl-engine` completely free of PostgreSQL, Redis, and MongoDB dependencies, communicating with `socl-control` solely over a shared Unix Domain Socket volume (`/run/socl-engine/socl-engine.sock`, mode `0600`, exclusive `.lock` file) using `/v3`:

- `POST /v3/jobs/execute`: validates non-empty groups/candidates, honors cancel tombstones, returns `200` idempotently on identical `(job_id, run_id)` and `409` on conflicting active runs.
- `GET /v3/jobs/{id}`: exposes authoritative execution state and `last_seq` for Go startup crash recovery.
- `GET /v3/jobs/{id}/events?after_seq=N`: append-only history + `tokio::sync::Notify` cursor stream with zero lag drops; closes immediately after emitting `JobFinished`.
- `POST /v3/jobs/{id}/cancel`: cancels active run or records a 60s tombstone if received prior to execute; returns `200` idempotently.
- `POST /v3/jobs/{id}/ack`: evicts finished jobs after PostgreSQL persists terminal state.
- `POST /v3/jobs/warm` & `POST /v3/calibrate`: bounded connection warm pool (cap 128, TTL 5s) and HTTP Date edge calibration.
- `SIGTERM`/`SIGINT`: stop accepting new work, cancel waiting jobs, wait up to 10s for in-flight HTTP POSTs to finish and emit `JobFinished`.

## Consequences

- Control-plane crashes no longer lose execution history or replay committed POSTs.
- Engine memory stays bounded via `ack` eviction plus a 10-minute un-acked TTL sweeper.
- Pre-dispatch HTTP framing and `partial` terminal status precedence are enforced inside Rust before emitting `JobFinished`.
