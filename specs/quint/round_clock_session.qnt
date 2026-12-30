// -*- mode: Quint; -*-
// SOCL-X Formal Spec 3: Two-Clock Frame, Per-Round Pacer, First-Choice Barrier & Singleflight Session
module round_clock_session {
  pure val ROUNDS: Set[str] = Set("r4", "r5")
  pure val GROUPS: Set[str] = Set("g1", "g2")

  type CalState = Uncalibrated | Valid | Stale | Rejected
  type CheckState = Pending | Passed | Failed | Cancelled
  type SfState = SfIdle | SfRunning | SfSucceeded | SfFailed

  var campusTime: int
  var trueOffset: int
  var calState: CalState
  var calPhase: int
  var timedFired: bool
  var firedAtCampus: int
  var targetCampus: int

  var pacerBusy: str -> bool
  var pacerDenied: str -> bool
  var roundOpen: str -> bool
  var roundDiscovered: str -> bool
  var noticeReady: str -> bool

  var prio1: str -> CheckState
  var budgetTimerStarted: bool

  var sfState: SfState
  var callerACancelled: bool
  var callerBResult: CheckState

  action init = all {
    campusTime' = 0,
    trueOffset' = 25, // campus clock offset relative to host
    calState' = Uncalibrated,
    calPhase' = 0,
    timedFired' = false,
    firedAtCampus' = 0,
    targetCampus' = 40,
    pacerBusy' = ROUNDS.mapBy(_ => false),
    pacerDenied' = ROUNDS.mapBy(_ => false),
    roundOpen' = ROUNDS.mapBy(_ => false),
    roundDiscovered' = ROUNDS.mapBy(_ => false),
    noticeReady' = ROUNDS.mapBy(_ => false),
    prio1' = GROUPS.mapBy(_ => Pending),
    budgetTimerStarted' = false,
    sfState' = SfIdle,
    callerACancelled' = false,
    callerBResult' = Pending,
  }

  action tick_clock = all {
    campusTime < 60,
    campusTime' = campusTime + 10,
    trueOffset' = trueOffset,
    calState' = calState,
    calPhase' = calPhase,
    timedFired' = timedFired,
    firedAtCampus' = firedAtCampus,
    targetCampus' = targetCampus,
    pacerBusy' = pacerBusy,
    pacerDenied' = pacerDenied,
    roundOpen' = roundOpen,
    roundDiscovered' = roundDiscovered,
    noticeReady' = noticeReady,
    prio1' = prio1,
    budgetTimerStarted' = budgetTimerStarted,
    sfState' = sfState,
    callerACancelled' = callerACancelled,
    callerBResult' = callerBResult,
  }

  action calibrate_ok = all {
    not(timedFired),
    calState' = Valid,
    calPhase' = calPhase + 1,
    campusTime' = campusTime,
    trueOffset' = trueOffset,
    timedFired' = timedFired,
    firedAtCampus' = firedAtCampus,
    targetCampus' = targetCampus,
    pacerBusy' = pacerBusy,
    pacerDenied' = pacerDenied,
    roundOpen' = roundOpen,
    roundDiscovered' = roundDiscovered,
    noticeReady' = noticeReady,
    prio1' = prio1,
    budgetTimerStarted' = budgetTimerStarted,
    sfState' = sfState,
    callerACancelled' = callerACancelled,
    callerBResult' = callerBResult,
  }

  action calibrate_reject = all {
    not(timedFired),
    calState' = Rejected,
    calPhase' = calPhase + 1,
    campusTime' = campusTime,
    trueOffset' = trueOffset,
    timedFired' = timedFired,
    firedAtCampus' = firedAtCampus,
    targetCampus' = targetCampus,
    pacerBusy' = pacerBusy,
    pacerDenied' = pacerDenied,
    roundOpen' = roundOpen,
    roundDiscovered' = roundDiscovered,
    noticeReady' = noticeReady,
    prio1' = prio1,
    budgetTimerStarted' = budgetTimerStarted,
    sfState' = sfState,
    callerACancelled' = callerACancelled,
    callerBResult' = callerBResult,
  }

  // Timed fire strictly requires valid calibration AND campusTime >= targetCampus
  action fire_timed = all {
    not(timedFired),
    calState == Valid,
    campusTime >= targetCampus,
    timedFired' = true,
    firedAtCampus' = campusTime,
    campusTime' = campusTime,
    trueOffset' = trueOffset,
    calState' = calState,
    calPhase' = calPhase,
    targetCampus' = targetCampus,
    pacerBusy' = pacerBusy,
    pacerDenied' = pacerDenied,
    roundOpen' = roundOpen,
    roundDiscovered' = roundDiscovered,
    noticeReady' = noticeReady,
    prio1' = prio1,
    budgetTimerStarted' = budgetTimerStarted,
    sfState' = sfState,
    callerACancelled' = callerACancelled,
    callerBResult' = callerBResult,
  }

  // Per-round pacer: busy and denied flags are scoped to roundKey r
  action pacer_open_round(r: str): bool = all {
    not(roundOpen.get(r)),
    roundOpen' = roundOpen.set(r, true),
    campusTime' = campusTime,
    trueOffset' = trueOffset,
    calState' = calState,
    calPhase' = calPhase,
    timedFired' = timedFired,
    firedAtCampus' = firedAtCampus,
    targetCampus' = targetCampus,
    pacerBusy' = pacerBusy,
    pacerDenied' = pacerDenied,
    roundDiscovered' = roundDiscovered,
    noticeReady' = noticeReady,
    prio1' = prio1,
    budgetTimerStarted' = budgetTimerStarted,
    sfState' = sfState,
    callerACancelled' = callerACancelled,
    callerBResult' = callerBResult,
  }

  action pacer_probe_start(r: str): bool = all {
    not(pacerBusy.get(r)),
    not(pacerDenied.get(r)),
    pacerBusy' = pacerBusy.set(r, true),
    campusTime' = campusTime,
    trueOffset' = trueOffset,
    calState' = calState,
    calPhase' = calPhase,
    timedFired' = timedFired,
    firedAtCampus' = firedAtCampus,
    targetCampus' = targetCampus,
    pacerDenied' = pacerDenied,
    roundOpen' = roundOpen,
    roundDiscovered' = roundDiscovered,
    noticeReady' = noticeReady,
    prio1' = prio1,
    budgetTimerStarted' = budgetTimerStarted,
    sfState' = sfState,
    callerACancelled' = callerACancelled,
    callerBResult' = callerBResult,
  }

  action pacer_probe_finish(r: str, denied: bool): bool = all {
    pacerBusy.get(r),
    pacerBusy' = pacerBusy.set(r, false),
    pacerDenied' = if (denied) pacerDenied.set(r, true) else pacerDenied,
    roundDiscovered' = if (not(denied) and roundOpen.get(r)) roundDiscovered.set(r, true) else roundDiscovered,
    noticeReady' = if (not(denied) and roundOpen.get(r)) noticeReady.set(r, true) else noticeReady,
    campusTime' = campusTime,
    trueOffset' = trueOffset,
    calState' = calState,
    calPhase' = calPhase,
    timedFired' = timedFired,
    firedAtCampus' = firedAtCampus,
    targetCampus' = targetCampus,
    roundOpen' = roundOpen,
    prio1' = prio1,
    budgetTimerStarted' = budgetTimerStarted,
    sfState' = sfState,
    callerACancelled' = callerACancelled,
    callerBResult' = callerBResult,
  }

  // First-choice barrier: budgetTimer starts ONLY once ALL groups' prio-1 checks settle
  action check_prio1(g: str, ok: bool): bool = {
    val nextPrio = prio1.set(g, if (ok) Passed else Failed)
    val allSettled = GROUPS.forall(k => nextPrio.get(k) != Pending)
    val nextBudget = if (allSettled) true else budgetTimerStarted
    all {
      prio1.get(g) == Pending,
      prio1' = nextPrio,
      budgetTimerStarted' = nextBudget,
      campusTime' = campusTime,
      trueOffset' = trueOffset,
      calState' = calState,
      calPhase' = calPhase,
      timedFired' = timedFired,
      firedAtCampus' = firedAtCampus,
      targetCampus' = targetCampus,
      pacerBusy' = pacerBusy,
      pacerDenied' = pacerDenied,
      roundOpen' = roundOpen,
      roundDiscovered' = roundDiscovered,
      noticeReady' = noticeReady,
      sfState' = sfState,
      callerACancelled' = callerACancelled,
      callerBResult' = callerBResult,
    }
  }

  // Singleflight session check isolated via context.WithoutCancel
  action sf_start = all {
    sfState == SfIdle,
    sfState' = SfRunning,
    campusTime' = campusTime,
    trueOffset' = trueOffset,
    calState' = calState,
    calPhase' = calPhase,
    timedFired' = timedFired,
    firedAtCampus' = firedAtCampus,
    targetCampus' = targetCampus,
    pacerBusy' = pacerBusy,
    pacerDenied' = pacerDenied,
    roundOpen' = roundOpen,
    roundDiscovered' = roundDiscovered,
    noticeReady' = noticeReady,
    prio1' = prio1,
    budgetTimerStarted' = budgetTimerStarted,
    callerACancelled' = callerACancelled,
    callerBResult' = callerBResult,
  }

  action sf_cancel_caller_a = all {
    sfState == SfRunning,
    not(callerACancelled),
    callerACancelled' = true,
    // Does NOT cancel sfState (context.WithoutCancel)
    sfState' = sfState,
    campusTime' = campusTime,
    trueOffset' = trueOffset,
    calState' = calState,
    calPhase' = calPhase,
    timedFired' = timedFired,
    firedAtCampus' = firedAtCampus,
    targetCampus' = targetCampus,
    pacerBusy' = pacerBusy,
    pacerDenied' = pacerDenied,
    roundOpen' = roundOpen,
    roundDiscovered' = roundDiscovered,
    noticeReady' = noticeReady,
    prio1' = prio1,
    budgetTimerStarted' = budgetTimerStarted,
    callerBResult' = callerBResult,
  }

  action sf_finish(ok: bool): bool = all {
    sfState == SfRunning,
    sfState' = if (ok) SfSucceeded else SfFailed,
    callerBResult' = if (ok) Passed else Failed,
    campusTime' = campusTime,
    trueOffset' = trueOffset,
    calState' = calState,
    calPhase' = calPhase,
    timedFired' = timedFired,
    firedAtCampus' = firedAtCampus,
    targetCampus' = targetCampus,
    pacerBusy' = pacerBusy,
    pacerDenied' = pacerDenied,
    roundOpen' = roundOpen,
    roundDiscovered' = roundDiscovered,
    noticeReady' = noticeReady,
    prio1' = prio1,
    budgetTimerStarted' = budgetTimerStarted,
    callerACancelled' = callerACancelled,
  }

  action step = any {
    tick_clock,
    calibrate_ok,
    calibrate_reject,
    fire_timed,
    nondet r = ROUNDS.oneOf()
    any {
      pacer_open_round(r),
      pacer_probe_start(r),
      pacer_probe_finish(r, false),
      pacer_probe_finish(r, true),
    },
    nondet g = GROUPS.oneOf()
    any {
      check_prio1(g, true),
      check_prio1(g, false),
    },
    sf_start,
    sf_cancel_caller_a,
    sf_finish(true),
    sf_finish(false),
  }

  // ---------- Safety Invariants ----------

  val inv_no_uncalibrated_timed_fire: bool =
    timedFired implies calState == Valid

  val inv_no_early_fire: bool =
    timedFired implies firedAtCampus >= targetCampus

  val inv_first_choices_protected: bool =
    budgetTimerStarted implies GROUPS.forall(g => prio1.get(g) != Pending)

  val inv_singleflight_cancel_isolation: bool =
    (callerACancelled and sfState == SfRunning) implies callerBResult == Pending

  val inv_pacer_notice_matches_open: bool =
    ROUNDS.forall(r => noticeReady.get(r) implies roundOpen.get(r))

  val inv_all_safety: bool = all {
    inv_no_uncalibrated_timed_fire,
    inv_no_early_fire,
    inv_first_choices_protected,
    inv_singleflight_cancel_isolation,
    inv_pacer_notice_matches_open,
  }

  // ---------- Unit Tests ----------
  run pacerRoundsIsolatedTest = {
    init
      .then(pacer_probe_start("r4"))
      .then(pacer_probe_finish("r4", true))
      .then(pacer_open_round("r5"))
      .then(pacer_probe_start("r5"))
      .then(pacer_probe_finish("r5", false))
      .expect(all {
        pacerDenied.get("r4"),
        not(pacerDenied.get("r5")),
        roundDiscovered.get("r5"),
        inv_all_safety,
      })
  }

  run firstChoiceBarrierTest = {
    init
      .then(check_prio1("g1", true))
      .then(all {
        not(budgetTimerStarted),
        check_prio1("g2", true),
      })
      .expect(all {
        budgetTimerStarted,
        inv_all_safety,
      })
  }

  run singleflightCancelIsolationTest = {
    init
      .then(sf_start)
      .then(sf_cancel_caller_a)
      .then(sf_finish(true))
      .expect(all {
        callerBResult == Passed,
        inv_all_safety,
      })
  }
}
