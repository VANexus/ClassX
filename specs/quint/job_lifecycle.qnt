// -*- mode: Quint; -*-
// SOCL-X Formal Spec 1: Job Lifecycle, Crash Recovery, Dispatch Fence & Reconciliation
module job_lifecycle {
  pure val JOBS: Set[str] = Set("j1", "j2")

  type JobStatus =
    | Draft
    | Armed
    | RunningPreflight
    | RunningDispatched
    | Reconciling
    | Succeeded
    | Partial
    | Failed
    | Cancelled
    | Archived

  type JobMode = Scheduled | WatchSingle | WatchContinuous | Manual

  type JobState = {
    status: JobStatus,
    mode: JobMode,
    personal: bool,
    round: int,
    fireAt: int,
    runId: int,
    dispatched: bool,
    attemptCount: int,
    filledGroups: int,
    totalGroups: int,
    pendingTargets: int,
    uncertainOutcome: bool,
    reconciled: bool,
    engineActive: bool,
    engineAcked: bool,
    engineFinished: bool,
    cancelRequested: bool,
    lastReason: str,
    deleted: bool,
  }

  var jobs: str -> JobState
  var globalRound: int
  var globalFireAt: int
  var controlAlive: bool
  var lastAction: str

  pure def isTerminal(s: JobStatus): bool =
    s == Succeeded or s == Partial or s == Failed or s == Cancelled or s == Archived

  pure def initialJob(m: JobMode, r: int, f: int, personal: bool): JobState = {
    status: Draft,
    mode: m,
    personal: personal,
    round: r,
    fireAt: f,
    runId: 0,
    dispatched: false,
    attemptCount: 0,
    filledGroups: 0,
    totalGroups: 2,
    pendingTargets: 2,
    uncertainOutcome: false,
    reconciled: false,
    engineActive: false,
    engineFinished: false,
    engineAcked: false,
    cancelRequested: false,
    lastReason: "",
    deleted: false,
  }

  pure def settledStatus(j: JobState, cancelled: bool, circuitFailed: bool): JobStatus =
    if (j.filledGroups == j.totalGroups) Succeeded
    else if (j.filledGroups > 0) Partial
    else if (cancelled) Cancelled
    else if (circuitFailed) Failed
    else Failed

  action init = all {
    jobs' = Map(
      "j1" -> initialJob(Scheduled, 4, 10, false),
      "j2" -> initialJob(WatchContinuous, 4, 0, true),
    ),
    globalRound' = 4,
    globalFireAt' = 10,
    controlAlive' = true,
    lastAction' = "init",
  }

  // User arms a draft job (never if already dispatched or attempted)
  action arm_job(id: str): bool = {
    val j = jobs.get(id)
    all {
      controlAlive,
      not(j.deleted),
      j.status == Draft,
      not(j.dispatched),
      j.attemptCount == 0,
      j.pendingTargets > 0,
      j.mode != Scheduled or j.fireAt > 0,
      jobs' = jobs.set(id, { ...j, status: Armed, lastReason: "" }),
      globalRound' = globalRound,
      globalFireAt' = globalFireAt,
      controlAlive' = controlAlive,
      lastAction' = "arm",
    }
  }

  action disarm_job(id: str): bool = {
    val j = jobs.get(id)
    all {
      controlAlive,
      not(j.deleted),
      j.status == Armed,
      jobs' = jobs.set(id, { ...j, status: Draft }),
      globalRound' = globalRound,
      globalFireAt' = globalFireAt,
      controlAlive' = controlAlive,
      lastAction' = "disarm",
    }
  }

  // Atomic DB claim into RunningPreflight (checks no prior dispatch or attempts)
  action claim_job(id: str): bool = {
    val j = jobs.get(id)
    all {
      controlAlive,
      not(j.deleted),
      j.status == Armed or (j.mode == Manual and j.status == Draft),
      not(j.dispatched),
      j.attemptCount == 0,
      j.pendingTargets > 0,
      jobs' = jobs.set(id, {
        ...j,
        status: RunningPreflight,
        runId: j.runId + 1,
        cancelRequested: false,
        lastReason: "",
      }),
      globalRound' = globalRound,
      globalFireAt' = globalFireAt,
      controlAlive' = controlAlive,
      lastAction' = "claim",
    }
  }

  action preflight_fail(id: str): bool = {
    val j = jobs.get(id)
    val nextSt =
      if (j.filledGroups > 0) settledStatus(j, j.cancelRequested, true)
      else if (j.cancelRequested) Cancelled
      else Failed
    all {
      controlAlive,
      j.status == RunningPreflight,
      not(j.dispatched),
      jobs' = jobs.set(id, {
        ...j,
        status: nextSt,
        pendingTargets: if (j.filledGroups > 0) 0 else j.pendingTargets,
        lastReason: if (j.cancelRequested) "cancelled" else "preflight_failed",
      }),
      globalRound' = globalRound,
      globalFireAt' = globalFireAt,
      controlAlive' = controlAlive,
      lastAction' = "preflight_fail",
    }
  }

  // Write dispatch fence BEFORE handing ExecutionRun to Rust engine (at-most-once per runId)
  action dispatch_to_engine(id: str): bool = {
    val j = jobs.get(id)
    all {
      controlAlive,
      j.status == RunningPreflight,
      not(j.dispatched),
      not(j.cancelRequested),
      jobs' = jobs.set(id, {
        ...j,
        status: RunningDispatched,
        dispatched: true,
        engineActive: true,
        engineFinished: false,
        engineAcked: false,
      }),
      globalRound' = globalRound,
      globalFireAt' = globalFireAt,
      controlAlive' = controlAlive,
      lastAction' = "dispatch",
    }
  }

  // Ingest one engine attempt outcome (filled, uncertain, or rejected)
  action engine_attempt(id: str, filled: bool, uncertain: bool): bool = {
    val j = jobs.get(id)
    val newFilled = if (filled and j.filledGroups < j.totalGroups) j.filledGroups + 1 else j.filledGroups
    val newPending = if (j.pendingTargets > 0) j.pendingTargets - 1 else 0
    all {
      j.engineActive,
      not(j.engineFinished),
      j.pendingTargets > 0,
      jobs' = jobs.set(id, {
        ...j,
        attemptCount: j.attemptCount + 1,
        filledGroups: newFilled,
        pendingTargets: newPending,
        uncertainOutcome: j.uncertainOutcome or filled or uncertain,
      }),
      globalRound' = globalRound,
      globalFireAt' = globalFireAt,
      controlAlive' = controlAlive,
      lastAction' = "attempt",
    }
  }

  // Engine finishes: never mask filledGroups > 0 with Failed or Cancelled
  action engine_finish(id: str, circuitFailed: bool): bool = {
    val j = jobs.get(id)
    val needReconcile = j.uncertainOutcome
    val finalSt = settledStatus(j, j.cancelRequested, circuitFailed)
    val nextSt =
      if (not(controlAlive)) j.status
      else if (needReconcile) Reconciling
      else finalSt
    all {
      j.engineActive,
      not(j.engineFinished),
      jobs' = jobs.set(id, {
        ...j,
        status: nextSt,
        engineActive: false,
        engineFinished: true,
        pendingTargets: 0,
        lastReason: if (circuitFailed and j.filledGroups == 0) "circuit_tripped" else j.lastReason,
      }),
      globalRound' = globalRound,
      globalFireAt' = globalFireAt,
      controlAlive' = controlAlive,
      lastAction' = "engine_finish",
    }
  }

  // Reconcile uncertain outcomes against enrolled results and ack engine
  action reconcile_and_ack(id: str): bool = {
    val j = jobs.get(id)
    val finalSt = settledStatus(j, j.cancelRequested, j.lastReason == "circuit_tripped")
    all {
      controlAlive,
      j.engineFinished,
      not(j.engineAcked),
      j.status == Reconciling or j.status == RunningDispatched or isTerminal(j.status),
      jobs' = jobs.set(id, {
        ...j,
        status: if (j.status == Archived) Archived else finalSt,
        pendingTargets: 0,
        reconciled: true,
        engineAcked: true,
      }),
      globalRound' = globalRound,
      globalFireAt' = globalFireAt,
      controlAlive' = controlAlive,
      lastAction' = "reconcile_ack",
    }
  }

  // Explicit user/admin cancellation: never overwrite partial/succeeded fills
  action cancel_job(id: str, reason: str): bool = {
    val j = jobs.get(id)
    val preDispatchSt = if (j.filledGroups > 0) settledStatus(j, true, false) else Cancelled
    val preDispatchPending = if (j.filledGroups > 0) 0 else j.pendingTargets
    all {
      controlAlive,
      not(j.deleted),
      j.status == Armed or j.status == RunningPreflight or j.status == RunningDispatched,
      jobs' = jobs.set(id,
        if (j.status == Armed)
          { ...j, status: preDispatchSt, pendingTargets: preDispatchPending, cancelRequested: true, lastReason: reason }
        else if (j.status == RunningPreflight)
          { ...j, status: preDispatchSt, pendingTargets: preDispatchPending, cancelRequested: true, lastReason: reason }
        else
          // RunningDispatched waits for engine finish preserving partial fills
          { ...j, cancelRequested: true, lastReason: reason }
      ),
      globalRound' = globalRound,
      globalFireAt' = globalFireAt,
      controlAlive' = controlAlive,
      lastAction' = "cancel",
    }
  }

  // Delete allowed ONLY for non-active, non-dispatched jobs; dispatched jobs must Archive
  action delete_job(id: str): bool = {
    val j = jobs.get(id)
    all {
      controlAlive,
      not(j.deleted),
      not(j.dispatched),
      j.runId == 0,
      j.filledGroups == 0,
      j.attemptCount == 0,
      j.status == Draft or j.status == Cancelled or j.status == Failed,
      jobs' = jobs.set(id, { ...j, deleted: true }),
      globalRound' = globalRound,
      globalFireAt' = globalFireAt,
      controlAlive' = controlAlive,
      lastAction' = "delete",
    }
  }

  action archive_job(id: str): bool = {
    val j = jobs.get(id)
    all {
      controlAlive,
      not(j.deleted),
      isTerminal(j.status),
      j.status != Archived,
      not(j.engineActive),
      jobs' = jobs.set(id, { ...j, status: Archived }),
      globalRound' = globalRound,
      globalFireAt' = globalFireAt,
      controlAlive' = controlAlive,
      lastAction' = "archive",
    }
  }

  // Admin changes round: disarms all non-personal armed scheduled jobs immediately
  action admin_change_round(newRound: int, newFireAt: int): bool = all {
    controlAlive,
    newRound >= 2 and newRound <= 5,
    newRound != globalRound,
    globalRound' = newRound,
    globalFireAt' = newFireAt,
    jobs' = JOBS.mapBy(id => {
      val j = jobs.get(id)
      if (not(j.deleted) and not(j.personal) and j.mode == Scheduled and j.status == Armed)
        { ...j, status: Draft, round: newRound, fireAt: newFireAt }
      else if (not(j.deleted) and not(j.personal) and j.mode == Scheduled and j.status == Draft)
        { ...j, round: newRound, fireAt: newFireAt }
      else j
    }),
    controlAlive' = controlAlive,
    lastAction' = "admin_change_round",
  }

  // Control plane crash & startup orphan recovery (never replays POST)
  action control_crash = all {
    controlAlive,
    controlAlive' = false,
    jobs' = jobs,
    globalRound' = globalRound,
    globalFireAt' = globalFireAt,
    lastAction' = "crash",
  }

  action control_recover = all {
    not(controlAlive),
    controlAlive' = true,
    jobs' = JOBS.mapBy(id => {
      val j = jobs.get(id)
      if (j.status == RunningPreflight)
        {
          ...j,
          status: if (j.filledGroups > 0) settledStatus(j, j.cancelRequested, true) else Failed,
          pendingTargets: if (j.filledGroups > 0) 0 else j.pendingTargets,
          lastReason: "orphan_preflight_recovered",
        }
      else if (j.status == RunningDispatched and j.engineFinished)
        { ...j, status: Reconciling, pendingTargets: 0 }
      else j
    }),
    globalRound' = globalRound,
    globalFireAt' = globalFireAt,
    lastAction' = "recover",
  }

  // Continuous watch re-arms a fresh run only after previous run finalized & reconciled
  action watch_rearm(id: str): bool = {
    val j = jobs.get(id)
    all {
      controlAlive,
      not(j.deleted),
      j.mode == WatchContinuous,
      j.status == Failed or j.status == Partial,
      not(j.engineActive),
      j.engineAcked or not(j.dispatched),
      j.filledGroups < j.totalGroups,
      j.lastReason != "circuit_tripped",
      jobs' = jobs.set(id, {
        ...j,
        status: Armed,
        dispatched: false,
        attemptCount: 0,
        pendingTargets: j.totalGroups - j.filledGroups,
        uncertainOutcome: false,
        reconciled: false,
        engineFinished: false,
        engineAcked: false,
        cancelRequested: false,
        lastReason: "",
      }),
      globalRound' = globalRound,
      globalFireAt' = globalFireAt,
      controlAlive' = controlAlive,
      lastAction' = "watch_rearm",
    }
  }

  action step = any {
    nondet id = JOBS.oneOf()
    any {
      arm_job(id),
      disarm_job(id),
      claim_job(id),
      preflight_fail(id),
      dispatch_to_engine(id),
      engine_attempt(id, true, false),
      engine_attempt(id, false, true),
      engine_attempt(id, false, false),
      engine_finish(id, false),
      engine_finish(id, true),
      reconcile_and_ack(id),
      cancel_job(id, "user_cancelled"),
      delete_job(id),
      archive_job(id),
      watch_rearm(id),
    },
    admin_change_round(if (globalRound == 4) 5 else 4, 20),
    control_crash,
    control_recover,
  }

  // ---------- Safety Invariants ----------

  val inv_no_delete_active_or_dispatched: bool =
    JOBS.forall(id => {
      val j = jobs.get(id)
      j.deleted implies (not(j.dispatched) and j.attemptCount == 0 and not(j.engineActive))
    })

  val inv_at_most_once_dispatch: bool =
    JOBS.forall(id => {
      val j = jobs.get(id)
      (j.status == Draft or j.status == Armed or j.status == RunningPreflight) implies not(j.dispatched)
    })

  val inv_partial_never_masked: bool =
    JOBS.forall(id => {
      val j = jobs.get(id)
      (isTerminal(j.status) and j.status != Archived and j.filledGroups > 0) implies
        (j.status == Succeeded or j.status == Partial)
    })

  val inv_no_orphaned_running_after_recovery: bool =
    (controlAlive and lastAction == "recover") implies
      JOBS.forall(id => jobs.get(id).status != RunningPreflight)

  val inv_terminal_targets_settled: bool =
    JOBS.forall(id => {
      val j = jobs.get(id)
      (j.status == Succeeded or j.status == Partial or j.status == Reconciling) implies
        j.pendingTargets == 0
    })

  val inv_uncertain_outcomes_reconciled: bool =
    JOBS.forall(id => {
      val j = jobs.get(id)
      (j.status == Succeeded or j.status == Partial) implies
        (not(j.uncertainOutcome) or j.reconciled)
    })

  val inv_cancel_linearizable: bool =
    JOBS.forall(id => {
      val j = jobs.get(id)
      (j.status == Cancelled) implies (not(j.engineActive) and j.filledGroups == 0)
    })

  val inv_settings_change_disarms_global: bool =
    JOBS.forall(id => {
      val j = jobs.get(id)
      (not(j.deleted) and not(j.personal) and j.mode == Scheduled and j.status == Armed) implies
        (j.round == globalRound and j.fireAt == globalFireAt)
    })

  val inv_all_safety: bool = all {
    inv_no_delete_active_or_dispatched,
    inv_at_most_once_dispatch,
    inv_partial_never_masked,
    inv_no_orphaned_running_after_recovery,
    inv_terminal_targets_settled,
    inv_uncertain_outcomes_reconciled,
    inv_cancel_linearizable,
    inv_settings_change_disarms_global,
  }

  // ---------- Temporal Properties (TLC + bounded Apalache) ----------
  temporal live_dispatched_eventually_reconciled_and_acked =
    always(
      JOBS.forall(id =>
        (jobs.get(id).engineFinished and not(jobs.get(id).engineAcked)) implies
          eventually(jobs.get(id).engineAcked)
      )
    )

  // ---------- Unit Tests ----------
  run happyPathTest = {
    init
      .then(arm_job("j1"))
      .then(claim_job("j1"))
      .then(dispatch_to_engine("j1"))
      .then(engine_attempt("j1", true, false))
      .then(engine_attempt("j1", true, false))
      .then(engine_finish("j1", false))
      .then(reconcile_and_ack("j1"))
      .expect(all {
        jobs.get("j1").status == Succeeded,
        jobs.get("j1").engineAcked,
        inv_all_safety,
      })
  }

  run circuitAfterPartialPreservesPartialTest = {
    init
      .then(arm_job("j1"))
      .then(claim_job("j1"))
      .then(dispatch_to_engine("j1"))
      .then(engine_attempt("j1", true, false))
      .then(engine_finish("j1", true))
      .then(reconcile_and_ack("j1"))
      .expect(all {
        jobs.get("j1").status == Partial,
        inv_all_safety,
      })
  }

  run cancelAfterPartialPreservesPartialTest = {
    init
      .then(arm_job("j1"))
      .then(claim_job("j1"))
      .then(dispatch_to_engine("j1"))
      .then(engine_attempt("j1", true, false))
      .then(cancel_job("j1", "user_cancelled"))
      .then(engine_finish("j1", false))
      .then(reconcile_and_ack("j1"))
      .expect(all {
        jobs.get("j1").status == Partial,
        inv_all_safety,
      })
  }

  run crashPreAndPostDispatchTest = {
    init
      .then(arm_job("j1"))
      .then(claim_job("j1"))
      .then(control_crash)
      .then(control_recover)
      .expect(all {
        jobs.get("j1").status == Failed,
        not(jobs.get("j1").dispatched),
        inv_all_safety,
      })
  }

  run roundChangeDisarmsGlobalTest = {
    init
      .then(arm_job("j1"))
      .then(admin_change_round(5, 20))
      .expect(all {
        jobs.get("j1").status == Draft,
        jobs.get("j1").round == 5,
        inv_all_safety,
      })
  }

  run watchRearmCancelPreservesPartialTest = {
    init
      .then(arm_job("j2"))
      .then(claim_job("j2"))
      .then(dispatch_to_engine("j2"))
      .then(engine_attempt("j2", true, false))
      .then(engine_finish("j2", false))
      .then(reconcile_and_ack("j2"))
      .then(watch_rearm("j2"))
      .then(cancel_job("j2", "user_cancelled"))
      .expect(all {
        jobs.get("j2").status == Partial,
        jobs.get("j2").pendingTargets == 0,
        jobs.get("j2").filledGroups == 1,
        inv_all_safety,
      })
  }
}
