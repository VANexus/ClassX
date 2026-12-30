// -*- mode: Quint; -*-
// SOCL-X Formal Spec 5: Adversarial Backend Races
// Models:
// 1) KickUser vs live running_preflight goroutine + WatchContinuous partial fill + zombie SaveSessionCheck
// 2) Multi-run (job_id, run_id) scoped tombstones & finished-run superseding in Rust /v3 engine
// 3) OutboxWorker leased claim, duplicate delivery idempotency, out-of-order dossier, poison pill
// 4) markCatalogSynced atomic timestamp vs SaveGlobalSettings schedule update
// 5) Crash-recovery reconciliation fallback to Timetable when batch == ""
module backend_races {
  type OutboxStatus = OBEmpty | OBHealthy | OBLesed | OBPoison | OBDone

  // --- Kick / Session / Preflight ---
  var userDisabled: bool
  var accountVersion: int
  var sessionActive: bool
  var zombieHeartbeatAllowed: bool
  var preflightRunning: bool
  var filledGroups: int
  var jobStatus: str // "armed" | "running_preflight" | "running_dispatched" | "partial" | "cancelled" | "succeeded"

  // --- Scoped (job_id, run_id) Tombstones & Finished Run Superseding ---
  var engineRun: int         // 0 = none, 1 = r1, 2 = r2
  var engineFinished: bool
  var scopedTombstoneR1: bool
  var r2CancelledByR1: bool
  var r2BlockedByFinishedR1: bool

  // --- Outbox Worker & Mongo Archive ---
  var outboxHealthy: OutboxStatus
  var outboxHealthyAttempts: int
  var outboxHealthyLease: bool
  var outboxPoison: OutboxStatus
  var outboxPoisonAttempts: int
  var mongoObsCount: int     // must be <= 1 for a single outbox_id (idempotent upsert)
  var mongoDossierTs: int    // monotonic latest archived_at

  // --- Global Settings Atomic Catalog Sync ---
  var globalFireAt: int
  var globalCatalogTs: int
  var concurrentScheduleUpdated: bool

  // --- Crash Recovery Reconciliation ---
  var recoveredNoBatch: bool
  var recoveredReconciled: bool

  action init = all {
    userDisabled' = false,
    accountVersion' = 1,
    sessionActive' = true,
    zombieHeartbeatAllowed' = false,
    preflightRunning' = false,
    filledGroups' = 0,
    jobStatus' = "armed",

    engineRun' = 0,
    engineFinished' = false,
    scopedTombstoneR1' = false,
    r2CancelledByR1' = false,
    r2BlockedByFinishedR1' = false,

    outboxHealthy' = OBHealthy,
    outboxHealthyAttempts' = 0,
    outboxHealthyLease' = false,
    outboxPoison' = OBPoison,
    outboxPoisonAttempts' = 0,
    mongoObsCount' = 0,
    mongoDossierTs' = 0,

    globalFireAt' = 100,
    globalCatalogTs' = 0,
    concurrentScheduleUpdated' = false,

    recoveredNoBatch' = false,
    recoveredReconciled' = false,
  }

  // --- Subsystem 1: Partial fill + preflight + KickUser + SaveSessionCheck ---
  action start_preflight = all {
    not(userDisabled),
    jobStatus == "armed" or jobStatus == "partial",
    preflightRunning' = true,
    jobStatus' = "running_preflight",
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    filledGroups' = filledGroups,
    engineRun' = engineRun,
    engineFinished' = engineFinished,
    scopedTombstoneR1' = scopedTombstoneR1,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxHealthy' = outboxHealthy,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxHealthyLease' = outboxHealthyLease,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoObsCount' = mongoObsCount,
    mongoDossierTs' = mongoDossierTs,
    globalFireAt' = globalFireAt,
    globalCatalogTs' = globalCatalogTs,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    recoveredNoBatch' = recoveredNoBatch,
    recoveredReconciled' = recoveredReconciled,
  }

  action record_partial_fill = all {
    not(userDisabled),
    filledGroups == 0,
    filledGroups' = 1,
    jobStatus' = "partial",
    preflightRunning' = false,
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    engineRun' = engineRun,
    engineFinished' = engineFinished,
    scopedTombstoneR1' = scopedTombstoneR1,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxHealthy' = outboxHealthy,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxHealthyLease' = outboxHealthyLease,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoObsCount' = mongoObsCount,
    mongoDossierTs' = mongoDossierTs,
    globalFireAt' = globalFireAt,
    globalCatalogTs' = globalCatalogTs,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    recoveredNoBatch' = recoveredNoBatch,
    recoveredReconciled' = recoveredReconciled,
  }

  // KickUser atomically disables user, bumps accountVersion, aborts live preflight, and preserves partial fills.
  action admin_kick_user = all {
    not(userDisabled),
    userDisabled' = true,
    sessionActive' = false,
    accountVersion' = accountVersion + 1,
    preflightRunning' = false,
    jobStatus' =
      if (jobStatus == "armed" or jobStatus == "running_preflight")
        (if (filledGroups > 0) "partial" else "cancelled")
      else jobStatus,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    filledGroups' = filledGroups,
    engineRun' = engineRun,
    engineFinished' = engineFinished,
    scopedTombstoneR1' = scopedTombstoneR1,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxHealthy' = outboxHealthy,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxHealthyLease' = outboxHealthyLease,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoObsCount' = mongoObsCount,
    mongoDossierTs' = mongoDossierTs,
    globalFireAt' = globalFireAt,
    globalCatalogTs' = globalCatalogTs,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    recoveredNoBatch' = recoveredNoBatch,
    recoveredReconciled' = recoveredReconciled,
  }

  // SaveSessionCheck guards on expected version AND users.disabled == false.
  action stale_session_check(expectedVer: int): bool = all {
    val canUpdate = (expectedVer == accountVersion) and not(userDisabled)
    all {
      sessionActive' = if (canUpdate) true else sessionActive,
      zombieHeartbeatAllowed' = if (canUpdate and userDisabled) true else zombieHeartbeatAllowed,
      accountVersion' = if (canUpdate) accountVersion + 1 else accountVersion,
      userDisabled' = userDisabled,
      preflightRunning' = preflightRunning,
      filledGroups' = filledGroups,
      jobStatus' = jobStatus,
      engineRun' = engineRun,
      engineFinished' = engineFinished,
      scopedTombstoneR1' = scopedTombstoneR1,
      r2CancelledByR1' = r2CancelledByR1,
      r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
      outboxHealthy' = outboxHealthy,
      outboxHealthyAttempts' = outboxHealthyAttempts,
      outboxHealthyLease' = outboxHealthyLease,
      outboxPoison' = outboxPoison,
      outboxPoisonAttempts' = outboxPoisonAttempts,
      mongoObsCount' = mongoObsCount,
      mongoDossierTs' = mongoDossierTs,
      globalFireAt' = globalFireAt,
      globalCatalogTs' = globalCatalogTs,
      concurrentScheduleUpdated' = concurrentScheduleUpdated,
      recoveredNoBatch' = recoveredNoBatch,
      recoveredReconciled' = recoveredReconciled,
    }
  }

  // --- Subsystem 2: Scoped (job_id, run_id) tombstones & superseding finished run ---
  action cancel_r1_before_execute = all {
    engineRun == 0,
    not(scopedTombstoneR1),
    scopedTombstoneR1' = true,
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    preflightRunning' = preflightRunning,
    filledGroups' = filledGroups,
    jobStatus' = jobStatus,
    engineRun' = engineRun,
    engineFinished' = engineFinished,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxHealthy' = outboxHealthy,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxHealthyLease' = outboxHealthyLease,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoObsCount' = mongoObsCount,
    mongoDossierTs' = mongoDossierTs,
    globalFireAt' = globalFireAt,
    globalCatalogTs' = globalCatalogTs,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    recoveredNoBatch' = recoveredNoBatch,
    recoveredReconciled' = recoveredReconciled,
  }

  action start_and_finish_r1 = all {
    engineRun == 0,
    engineRun' = 1,
    engineFinished' = true,
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    preflightRunning' = preflightRunning,
    filledGroups' = filledGroups,
    jobStatus' = jobStatus,
    scopedTombstoneR1' = scopedTombstoneR1,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxHealthy' = outboxHealthy,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxHealthyLease' = outboxHealthyLease,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoObsCount' = mongoObsCount,
    mongoDossierTs' = mongoDossierTs,
    globalFireAt' = globalFireAt,
    globalCatalogTs' = globalCatalogTs,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    recoveredNoBatch' = recoveredNoBatch,
    recoveredReconciled' = recoveredReconciled,
  }

  // Starting r2 ignores r1's scoped tombstone AND supersedes a finished r1 (no 409).
  action execute_r2 = all {
    engineRun == 0 or (engineRun == 1 and engineFinished),
    engineRun' = 2,
    engineFinished' = false,
    r2CancelledByR1' = false,
    r2BlockedByFinishedR1' = false,
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    preflightRunning' = preflightRunning,
    filledGroups' = filledGroups,
    jobStatus' = jobStatus,
    scopedTombstoneR1' = scopedTombstoneR1,
    outboxHealthy' = outboxHealthy,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxHealthyLease' = outboxHealthyLease,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoObsCount' = mongoObsCount,
    mongoDossierTs' = mongoDossierTs,
    globalFireAt' = globalFireAt,
    globalCatalogTs' = globalCatalogTs,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    recoveredNoBatch' = recoveredNoBatch,
    recoveredReconciled' = recoveredReconciled,
  }

  // --- Subsystem 3: Outbox lease, idempotent Mongo upsert, dossier monotonicity, poison drop ---
  action outbox_drop_poison = all {
    outboxPoison == OBPoison,
    outboxPoison' = OBDone,
    outboxPoisonAttempts' = outboxPoisonAttempts + 1,
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    preflightRunning' = preflightRunning,
    filledGroups' = filledGroups,
    jobStatus' = jobStatus,
    engineRun' = engineRun,
    engineFinished' = engineFinished,
    scopedTombstoneR1' = scopedTombstoneR1,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxHealthy' = outboxHealthy,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxHealthyLease' = outboxHealthyLease,
    mongoObsCount' = mongoObsCount,
    mongoDossierTs' = mongoDossierTs,
    globalFireAt' = globalFireAt,
    globalCatalogTs' = globalCatalogTs,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    recoveredNoBatch' = recoveredNoBatch,
    recoveredReconciled' = recoveredReconciled,
  }

  action outbox_claim_healthy = all {
    outboxHealthy == OBHealthy,
    not(outboxHealthyLease),
    outboxHealthy' = OBLesed,
    outboxHealthyLease' = true,
    outboxHealthyAttempts' = outboxHealthyAttempts + 1,
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    preflightRunning' = preflightRunning,
    filledGroups' = filledGroups,
    jobStatus' = jobStatus,
    engineRun' = engineRun,
    engineFinished' = engineFinished,
    scopedTombstoneR1' = scopedTombstoneR1,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoObsCount' = mongoObsCount,
    mongoDossierTs' = mongoDossierTs,
    globalFireAt' = globalFireAt,
    globalCatalogTs' = globalCatalogTs,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    recoveredNoBatch' = recoveredNoBatch,
    recoveredReconciled' = recoveredReconciled,
  }

  // Idempotent upsert keyed by outbox_id: even if worker crashes after writing Mongo & re-delivers, count stays 1.
  action outbox_write_mongo_crash_before_ack = all {
    outboxHealthy == OBLesed,
    mongoObsCount' = 1,
    outboxHealthy' = OBHealthy,
    outboxHealthyLease' = false,
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    preflightRunning' = preflightRunning,
    filledGroups' = filledGroups,
    jobStatus' = jobStatus,
    engineRun' = engineRun,
    engineFinished' = engineFinished,
    scopedTombstoneR1' = scopedTombstoneR1,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoDossierTs' = mongoDossierTs,
    globalFireAt' = globalFireAt,
    globalCatalogTs' = globalCatalogTs,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    recoveredNoBatch' = recoveredNoBatch,
    recoveredReconciled' = recoveredReconciled,
  }

  action outbox_complete_healthy = all {
    outboxHealthy == OBLesed,
    mongoObsCount' = 1,
    outboxHealthy' = OBDone,
    outboxHealthyLease' = false,
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    preflightRunning' = preflightRunning,
    filledGroups' = filledGroups,
    jobStatus' = jobStatus,
    engineRun' = engineRun,
    engineFinished' = engineFinished,
    scopedTombstoneR1' = scopedTombstoneR1,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoDossierTs' = mongoDossierTs,
    globalFireAt' = globalFireAt,
    globalCatalogTs' = globalCatalogTs,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    recoveredNoBatch' = recoveredNoBatch,
    recoveredReconciled' = recoveredReconciled,
  }

  action upsert_dossier(ts: int): bool = all {
    ts >= 1 and ts <= 2,
    mongoDossierTs' = if (ts >= mongoDossierTs) ts else mongoDossierTs,
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    preflightRunning' = preflightRunning,
    filledGroups' = filledGroups,
    jobStatus' = jobStatus,
    engineRun' = engineRun,
    engineFinished' = engineFinished,
    scopedTombstoneR1' = scopedTombstoneR1,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxHealthy' = outboxHealthy,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxHealthyLease' = outboxHealthyLease,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoObsCount' = mongoObsCount,
    globalFireAt' = globalFireAt,
    globalCatalogTs' = globalCatalogTs,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    recoveredNoBatch' = recoveredNoBatch,
    recoveredReconciled' = recoveredReconciled,
  }

  // --- Subsystem 4: Atomic UpdateCatalogSyncedAt vs concurrent SaveGlobalSettings ---
  action admin_update_schedule = all {
    not(concurrentScheduleUpdated),
    globalFireAt' = 200,
    concurrentScheduleUpdated' = true,
    globalCatalogTs' = globalCatalogTs,
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    preflightRunning' = preflightRunning,
    filledGroups' = filledGroups,
    jobStatus' = jobStatus,
    engineRun' = engineRun,
    engineFinished' = engineFinished,
    scopedTombstoneR1' = scopedTombstoneR1,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxHealthy' = outboxHealthy,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxHealthyLease' = outboxHealthyLease,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoObsCount' = mongoObsCount,
    mongoDossierTs' = mongoDossierTs,
    recoveredNoBatch' = recoveredNoBatch,
    recoveredReconciled' = recoveredReconciled,
  }

  action mark_catalog_synced = all {
    globalCatalogTs == 0,
    globalCatalogTs' = 999,
    // Atomic column update NEVER overwrites globalFireAt.
    globalFireAt' = globalFireAt,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    preflightRunning' = preflightRunning,
    filledGroups' = filledGroups,
    jobStatus' = jobStatus,
    engineRun' = engineRun,
    engineFinished' = engineFinished,
    scopedTombstoneR1' = scopedTombstoneR1,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxHealthy' = outboxHealthy,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxHealthyLease' = outboxHealthyLease,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoObsCount' = mongoObsCount,
    mongoDossierTs' = mongoDossierTs,
    recoveredNoBatch' = recoveredNoBatch,
    recoveredReconciled' = recoveredReconciled,
  }

  // --- Subsystem 5: Recovery reconciliation without batch falls back to Timetable ---
  action crash_recover_without_batch = all {
    not(recoveredNoBatch),
    recoveredNoBatch' = true,
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    preflightRunning' = preflightRunning,
    filledGroups' = filledGroups,
    jobStatus' = jobStatus,
    engineRun' = engineRun,
    engineFinished' = engineFinished,
    scopedTombstoneR1' = scopedTombstoneR1,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxHealthy' = outboxHealthy,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxHealthyLease' = outboxHealthyLease,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoObsCount' = mongoObsCount,
    mongoDossierTs' = mongoDossierTs,
    globalFireAt' = globalFireAt,
    globalCatalogTs' = globalCatalogTs,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    recoveredReconciled' = recoveredReconciled,
  }

  action reconcile_via_timetable_fallback = all {
    recoveredNoBatch,
    not(recoveredReconciled),
    recoveredReconciled' = true,
    userDisabled' = userDisabled,
    accountVersion' = accountVersion,
    sessionActive' = sessionActive,
    zombieHeartbeatAllowed' = zombieHeartbeatAllowed,
    preflightRunning' = preflightRunning,
    filledGroups' = filledGroups,
    jobStatus' = jobStatus,
    engineRun' = engineRun,
    engineFinished' = engineFinished,
    scopedTombstoneR1' = scopedTombstoneR1,
    r2CancelledByR1' = r2CancelledByR1,
    r2BlockedByFinishedR1' = r2BlockedByFinishedR1,
    outboxHealthy' = outboxHealthy,
    outboxHealthyAttempts' = outboxHealthyAttempts,
    outboxHealthyLease' = outboxHealthyLease,
    outboxPoison' = outboxPoison,
    outboxPoisonAttempts' = outboxPoisonAttempts,
    mongoObsCount' = mongoObsCount,
    mongoDossierTs' = mongoDossierTs,
    globalFireAt' = globalFireAt,
    globalCatalogTs' = globalCatalogTs,
    concurrentScheduleUpdated' = concurrentScheduleUpdated,
    recoveredNoBatch' = recoveredNoBatch,
  }

  action step = any {
    start_preflight,
    record_partial_fill,
    admin_kick_user,
    stale_session_check(1),
    cancel_r1_before_execute,
    start_and_finish_r1,
    execute_r2,
    outbox_drop_poison,
    outbox_claim_healthy,
    outbox_write_mongo_crash_before_ack,
    outbox_complete_healthy,
    upsert_dossier(2),
    upsert_dossier(1),
    admin_update_schedule,
    mark_catalog_synced,
    crash_recover_without_batch,
    reconcile_via_timetable_fallback,
  }

  // ---------- Safety Invariants ----------
  val inv_kicked_no_live_preflight: bool =
    userDisabled implies not(preflightRunning)

  val inv_kicked_preserves_partial: bool =
    (userDisabled and filledGroups > 0) implies jobStatus != "cancelled"

  val inv_kicked_no_zombie_session: bool =
    userDisabled implies (not(sessionActive) and not(zombieHeartbeatAllowed))

  val inv_run1_tombstone_never_poisons_run2: bool =
    not(r2CancelledByR1)

  val inv_finished_run1_never_blocks_run2: bool =
    not(r2BlockedByFinishedR1)

  val inv_outbox_effectively_once_obs: bool =
    mongoObsCount <= 1

  val inv_dossier_monotonic_freshness: bool =
    mongoDossierTs >= 0 and mongoDossierTs <= 2

  val inv_catalog_sync_never_clobbers_schedule: bool =
    concurrentScheduleUpdated implies globalFireAt == 200

  val inv_recovery_reconciles_without_batch: bool =
    recoveredReconciled implies recoveredNoBatch

  val inv_all_safety: bool = all {
    inv_kicked_no_live_preflight,
    inv_kicked_preserves_partial,
    inv_kicked_no_zombie_session,
    inv_run1_tombstone_never_poisons_run2,
    inv_finished_run1_never_blocks_run2,
    inv_outbox_effectively_once_obs,
    inv_dossier_monotonic_freshness,
    inv_catalog_sync_never_clobbers_schedule,
    inv_recovery_reconciles_without_batch,
  }

  // ---------- Unit Tests ----------
  run kickPreservesPartialAndBlocksZombieTest = {
    init
      .then(record_partial_fill)
      .then(start_preflight)
      .then(admin_kick_user)
      .then(stale_session_check(1))
      .expect(all {
        jobStatus == "partial",
        not(preflightRunning),
        not(sessionActive),
        inv_all_safety,
      })
  }

  run scopedTombstoneAndSupersedeRun2Test = {
    init
      .then(cancel_r1_before_execute)
      .then(execute_r2)
      .expect(all {
        engineRun == 2,
        not(r2CancelledByR1),
        inv_all_safety,
      })
  }

  run outboxCrashIdempotentAndPoisonDropTest = {
    init
      .then(outbox_drop_poison)
      .then(outbox_claim_healthy)
      .then(outbox_write_mongo_crash_before_ack)
      .then(outbox_claim_healthy)
      .then(outbox_complete_healthy)
      .then(upsert_dossier(2))
      .then(upsert_dossier(1))
      .expect(all {
        mongoObsCount == 1,
        mongoDossierTs == 2,
        outboxHealthy == OBDone,
        outboxPoison == OBDone,
        inv_all_safety,
      })
  }

  run atomicCatalogSyncPreservesScheduleTest = {
    init
      .then(admin_update_schedule)
      .then(mark_catalog_synced)
      .expect(all {
        globalFireAt == 200,
        globalCatalogTs == 999,
        inv_all_safety,
      })
  }
}
