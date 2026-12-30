# SOCL-X Domain Glossary (`CONTEXT.md`)

Canonical domain vocabulary for code, specs (`specs/quint/*.qnt`), ADRs, and architecture reviews. Keep code symbols, UI labels, and formal specs aligned with these terms.

| Term | Meaning |
| --- | --- |
| **Student** | An authenticated user identified by a verified campus student number returned from the university portal (`jwxt`). |
| **CampusSession** | A verified `JSESSIONID` credential bound to a `Student`, stored encrypted in PostgreSQL with an explicit status (`disconnected`, `active`, `expired`, `rebind_required`) and optimistic version counter. |
| **RoundWindow** | A published registration time range (`selectionTerm`, `roundNumber` in `2..5`, `startAt`, `endAt`) read from the portal's `xklc_list` table. |
| **SelectionBatch** | A live 32-hex `jx0502zbid` entry link belonging to an open `RoundWindow`, confirmed via `xsxk_index` and `xklc_view` selection controls. |
| **CourseCatalog** | The shared catalog of teaching classes (`classId`, `endpoint`, `courseCode`, `credits`, `scheduleRaw`, `seats`) synced into PostgreSQL and snapshotted asynchronously to MongoDB. |
| **VolunteerTicket** | A student's ordered draft selection plan composed of one or more `VolunteerGroup` entries before saving as a `Job`. |
| **VolunteerGroup** | A logical slot (keyed by `groupKey`) whose candidates are tried in ascending `priority` order; at most one candidate may fill per group. |
| **Job** | A persistent execution intent (`draft`, `armed`, `running_preflight`, `running_dispatched`, `reconciling`, `succeeded`, `partial`, `failed`, `cancelled`, `archived`) owned by one `Student`. |
| **Target** | One teaching class candidate inside a `Job`'s `VolunteerGroup`, tracking its own status (`pending`, `submitted`, `skipped`, `failed`) and reconciliation level. |
| **ExecutionRun** | One concrete dispatch attempt identified by `(jobId, runId)` carrying the clock offset, validated targets, and fallback policy handed to the Rust engine. |
| **ExecutionEvent** | A strictly monotonic sequenced event (`seq = 1..N`) emitted by `socl-engine` over `/v3/jobs/{id}/events?after_seq=N` and retained until explicit `ack`. |
| **Attempt** | A recorded HTTP submission outcome for one `(jobId, runId, engineSeq)` wave, deduplicated in PostgreSQL and never replayed after an uncertain transport error. |
| **Reconciliation** | Post-execution read-only verification against the portal's enrolled results (`comeXkjglb`), yielding `exact_class_id`, `fallback_course_schedule`, or `unconfirmed`. |
| **ClockCalibration** | A measured HTTP `Date` jump-edge offset (`serverOffsetMs`, `rttP50Us`, `rttP99Us`, `samples`) cached in Redis for a configured target URL and validated before any timed dispatch. |
| **TelemetryStream** | A per-student resumable Redis Streams feed (`Last-Event-ID`) exposed over `GET /api/stream`, closed immediately when a student is kicked or disabled. |
| **ArchiveRecord** | An asynchronous MongoDB document (`job_audit_archives`, `seat_observations`, `catalog_snapshots`) materialized from PostgreSQL's transactional outbox outside the commit hot path. |
| **WatchPolicy** | Execution behavior for余量捡漏 watch jobs: `single_shot` (stop after first triggered run) or `continuous` (re-arm remaining pending groups after cooldown). |
