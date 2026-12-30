-------------------------- MODULE round_clock_session --------------------------

EXTENDS Integers, Sequences, FiniteSets, TLC, Apalache, Variants

VARIABLE
  (*
    @type: (Str -> Bool);
  *)
  pacerDenied

VARIABLE
  (*
    @type: (Str -> Bool);
  *)
  roundOpen

VARIABLE
  (*
    @type: (Str -> Bool);
  *)
  roundDiscovered

VARIABLE
  (*
    @type: (Str -> Bool);
  *)
  noticeReady

VARIABLE
  (*
    @type: Bool;
  *)
  budgetTimerStarted

(*
  @type: (() => Set(Str));
*)
GROUPS == { "g1", "g2" }

VARIABLE
  (*
    @type: Bool;
  *)
  callerACancelled

(*
  @type: (() => Set(Str));
*)
ROUNDS == { "r4", "r5" }

VARIABLE
  (*
    @type: Int;
  *)
  campusTime

VARIABLE
  (*
    @type: Int;
  *)
  trueOffset

VARIABLE
  (*
    @type: Int;
  *)
  calPhase

VARIABLE
  (*
    @type: Bool;
  *)
  timedFired

VARIABLE
  (*
    @type: Int;
  *)
  firedAtCampus

VARIABLE
  (*
    @type: Int;
  *)
  targetCampus

VARIABLE
  (*
    @type: (Str -> Bool);
  *)
  pacerBusy

VARIABLE
  (*
    @type: (Str -> Cancelled({ tag: Str }) | Failed({ tag: Str }) | Passed({ tag: Str }) | Pending({ tag: Str }));
  *)
  prio1

VARIABLE
  (*
    @type: SfFailed({ tag: Str }) | SfIdle({ tag: Str }) | SfRunning({ tag: Str }) | SfSucceeded({ tag: Str });
  *)
  sfState

VARIABLE
  (*
    @type: Cancelled({ tag: Str }) | Failed({ tag: Str }) | Passed({ tag: Str }) | Pending({ tag: Str });
  *)
  callerBResult

(*
  @type: (() => Rejected({ tag: Str }) | Stale({ tag: Str }) | Uncalibrated({ tag: Str }) | Valid({ tag: Str }));
*)
Uncalibrated == Variant("Uncalibrated", [tag |-> "UNIT"])

(*
  @type: (() => Rejected({ tag: Str }) | Stale({ tag: Str }) | Uncalibrated({ tag: Str }) | Valid({ tag: Str }));
*)
Valid == Variant("Valid", [tag |-> "UNIT"])

(*
  @type: (() => Rejected({ tag: Str }) | Stale({ tag: Str }) | Uncalibrated({ tag: Str }) | Valid({ tag: Str }));
*)
Stale == Variant("Stale", [tag |-> "UNIT"])

(*
  @type: (() => Rejected({ tag: Str }) | Stale({ tag: Str }) | Uncalibrated({ tag: Str }) | Valid({ tag: Str }));
*)
Rejected == Variant("Rejected", [tag |-> "UNIT"])

(*
  @type: (() => Cancelled({ tag: Str }) | Failed({ tag: Str }) | Passed({ tag: Str }) | Pending({ tag: Str }));
*)
Pending == Variant("Pending", [tag |-> "UNIT"])

(*
  @type: (() => Cancelled({ tag: Str }) | Failed({ tag: Str }) | Passed({ tag: Str }) | Pending({ tag: Str }));
*)
Passed == Variant("Passed", [tag |-> "UNIT"])

(*
  @type: (() => Cancelled({ tag: Str }) | Failed({ tag: Str }) | Passed({ tag: Str }) | Pending({ tag: Str }));
*)
Failed == Variant("Failed", [tag |-> "UNIT"])

(*
  @type: (() => Cancelled({ tag: Str }) | Failed({ tag: Str }) | Passed({ tag: Str }) | Pending({ tag: Str }));
*)
Cancelled == Variant("Cancelled", [tag |-> "UNIT"])

(*
  @type: (() => SfFailed({ tag: Str }) | SfIdle({ tag: Str }) | SfRunning({ tag: Str }) | SfSucceeded({ tag: Str }));
*)
SfIdle == Variant("SfIdle", [tag |-> "UNIT"])

(*
  @type: (() => SfFailed({ tag: Str }) | SfIdle({ tag: Str }) | SfRunning({ tag: Str }) | SfSucceeded({ tag: Str }));
*)
SfRunning == Variant("SfRunning", [tag |-> "UNIT"])

(*
  @type: (() => SfFailed({ tag: Str }) | SfIdle({ tag: Str }) | SfRunning({ tag: Str }) | SfSucceeded({ tag: Str }));
*)
SfSucceeded == Variant("SfSucceeded", [tag |-> "UNIT"])

(*
  @type: (() => SfFailed({ tag: Str }) | SfIdle({ tag: Str }) | SfRunning({ tag: Str }) | SfSucceeded({ tag: Str }));
*)
SfFailed == Variant("SfFailed", [tag |-> "UNIT"])

VARIABLE
  (*
    @type: Rejected({ tag: Str }) | Stale({ tag: Str }) | Uncalibrated({ tag: Str }) | Valid({ tag: Str });
  *)
  calState

(*
  @type: (() => Bool);
*)
inv_pacer_notice_matches_open ==
  \A r_1016 \in ROUNDS: noticeReady[r_1016] => roundOpen[r_1016]

(*
  @type: (() => Bool);
*)
inv_no_early_fire == timedFired => firedAtCampus >= targetCampus

(*
  @type: (() => Bool);
*)
inv_singleflight_cancel_isolation ==
  callerACancelled /\ sfState = SfRunning => callerBResult = Pending

(*
  @type: (() => Bool);
*)
init ==
  campusTime = 0
    /\ trueOffset = 25
    /\ calState = Uncalibrated
    /\ calPhase = 0
    /\ timedFired = FALSE
    /\ firedAtCampus = 0
    /\ targetCampus = 40
    /\ pacerBusy = [ id__149 \in ROUNDS |-> FALSE ]
    /\ pacerDenied = [ id__156 \in ROUNDS |-> FALSE ]
    /\ roundOpen = [ id__163 \in ROUNDS |-> FALSE ]
    /\ roundDiscovered = [ id__170 \in ROUNDS |-> FALSE ]
    /\ noticeReady = [ id__177 \in ROUNDS |-> FALSE ]
    /\ prio1 = [ id__184 \in GROUPS |-> Pending ]
    /\ budgetTimerStarted = FALSE
    /\ sfState = SfIdle
    /\ callerACancelled = FALSE
    /\ callerBResult = Pending

(*
  @type: (() => Bool);
*)
tick_clock ==
  campusTime < 60
    /\ campusTime' := campusTime + 10
    /\ trueOffset' := trueOffset
    /\ calState' := calState
    /\ calPhase' := calPhase
    /\ timedFired' := timedFired
    /\ firedAtCampus' := firedAtCampus
    /\ targetCampus' := targetCampus
    /\ pacerBusy' := pacerBusy
    /\ pacerDenied' := pacerDenied
    /\ roundOpen' := roundOpen
    /\ roundDiscovered' := roundDiscovered
    /\ noticeReady' := noticeReady
    /\ prio1' := prio1
    /\ budgetTimerStarted' := budgetTimerStarted
    /\ sfState' := sfState
    /\ callerACancelled' := callerACancelled
    /\ callerBResult' := callerBResult

(*
  @type: (() => Bool);
*)
calibrate_ok ==
  ~timedFired
    /\ calState' := Valid
    /\ calPhase' := calPhase + 1
    /\ campusTime' := campusTime
    /\ trueOffset' := trueOffset
    /\ timedFired' := timedFired
    /\ firedAtCampus' := firedAtCampus
    /\ targetCampus' := targetCampus
    /\ pacerBusy' := pacerBusy
    /\ pacerDenied' := pacerDenied
    /\ roundOpen' := roundOpen
    /\ roundDiscovered' := roundDiscovered
    /\ noticeReady' := noticeReady
    /\ prio1' := prio1
    /\ budgetTimerStarted' := budgetTimerStarted
    /\ sfState' := sfState
    /\ callerACancelled' := callerACancelled
    /\ callerBResult' := callerBResult

(*
  @type: (() => Bool);
*)
calibrate_reject ==
  ~timedFired
    /\ calState' := Rejected
    /\ calPhase' := calPhase + 1
    /\ campusTime' := campusTime
    /\ trueOffset' := trueOffset
    /\ timedFired' := timedFired
    /\ firedAtCampus' := firedAtCampus
    /\ targetCampus' := targetCampus
    /\ pacerBusy' := pacerBusy
    /\ pacerDenied' := pacerDenied
    /\ roundOpen' := roundOpen
    /\ roundDiscovered' := roundDiscovered
    /\ noticeReady' := noticeReady
    /\ prio1' := prio1
    /\ budgetTimerStarted' := budgetTimerStarted
    /\ sfState' := sfState
    /\ callerACancelled' := callerACancelled
    /\ callerBResult' := callerBResult

(*
  @type: (() => Bool);
*)
fire_timed ==
  ~timedFired
    /\ calState = Valid
    /\ campusTime >= targetCampus
    /\ timedFired' := TRUE
    /\ firedAtCampus' := campusTime
    /\ campusTime' := campusTime
    /\ trueOffset' := trueOffset
    /\ calState' := calState
    /\ calPhase' := calPhase
    /\ targetCampus' := targetCampus
    /\ pacerBusy' := pacerBusy
    /\ pacerDenied' := pacerDenied
    /\ roundOpen' := roundOpen
    /\ roundDiscovered' := roundDiscovered
    /\ noticeReady' := noticeReady
    /\ prio1' := prio1
    /\ budgetTimerStarted' := budgetTimerStarted
    /\ sfState' := sfState
    /\ callerACancelled' := callerACancelled
    /\ callerBResult' := callerBResult

(*
  @type: ((Str) => Bool);
*)
pacer_open_round(r_497) ==
  ~(roundOpen[r_497])
    /\ roundOpen' := [ roundOpen EXCEPT ![r_497] = TRUE ]
    /\ campusTime' := campusTime
    /\ trueOffset' := trueOffset
    /\ calState' := calState
    /\ calPhase' := calPhase
    /\ timedFired' := timedFired
    /\ firedAtCampus' := firedAtCampus
    /\ targetCampus' := targetCampus
    /\ pacerBusy' := pacerBusy
    /\ pacerDenied' := pacerDenied
    /\ roundDiscovered' := roundDiscovered
    /\ noticeReady' := noticeReady
    /\ prio1' := prio1
    /\ budgetTimerStarted' := budgetTimerStarted
    /\ sfState' := sfState
    /\ callerACancelled' := callerACancelled
    /\ callerBResult' := callerBResult

(*
  @type: ((Str) => Bool);
*)
pacer_probe_start(r_565) ==
  ~(pacerBusy[r_565])
    /\ ~(pacerDenied[r_565])
    /\ pacerBusy' := [ pacerBusy EXCEPT ![r_565] = TRUE ]
    /\ campusTime' := campusTime
    /\ trueOffset' := trueOffset
    /\ calState' := calState
    /\ calPhase' := calPhase
    /\ timedFired' := timedFired
    /\ firedAtCampus' := firedAtCampus
    /\ targetCampus' := targetCampus
    /\ pacerDenied' := pacerDenied
    /\ roundOpen' := roundOpen
    /\ roundDiscovered' := roundDiscovered
    /\ noticeReady' := noticeReady
    /\ prio1' := prio1
    /\ budgetTimerStarted' := budgetTimerStarted
    /\ sfState' := sfState
    /\ callerACancelled' := callerACancelled
    /\ callerBResult' := callerBResult

(*
  @type: ((Str, Bool) => Bool);
*)
pacer_probe_finish(r_658, denied_658) ==
  pacerBusy[r_658]
    /\ pacerBusy' := [ pacerBusy EXCEPT ![r_658] = FALSE ]
    /\ pacerDenied'
      := (IF denied_658
      THEN [ pacerDenied EXCEPT ![r_658] = TRUE ]
      ELSE pacerDenied)
    /\ roundDiscovered'
      := (IF ~denied_658 /\ roundOpen[r_658]
      THEN [ roundDiscovered EXCEPT ![r_658] = TRUE ]
      ELSE roundDiscovered)
    /\ noticeReady'
      := (IF ~denied_658 /\ roundOpen[r_658]
      THEN [ noticeReady EXCEPT ![r_658] = TRUE ]
      ELSE noticeReady)
    /\ campusTime' := campusTime
    /\ trueOffset' := trueOffset
    /\ calState' := calState
    /\ calPhase' := calPhase
    /\ timedFired' := timedFired
    /\ firedAtCampus' := firedAtCampus
    /\ targetCampus' := targetCampus
    /\ roundOpen' := roundOpen
    /\ prio1' := prio1
    /\ budgetTimerStarted' := budgetTimerStarted
    /\ sfState' := sfState
    /\ callerACancelled' := callerACancelled
    /\ callerBResult' := callerBResult

(*
  @type: (() => Bool);
*)
sf_start ==
  sfState = SfIdle
    /\ sfState' := SfRunning
    /\ campusTime' := campusTime
    /\ trueOffset' := trueOffset
    /\ calState' := calState
    /\ calPhase' := calPhase
    /\ timedFired' := timedFired
    /\ firedAtCampus' := firedAtCampus
    /\ targetCampus' := targetCampus
    /\ pacerBusy' := pacerBusy
    /\ pacerDenied' := pacerDenied
    /\ roundOpen' := roundOpen
    /\ roundDiscovered' := roundDiscovered
    /\ noticeReady' := noticeReady
    /\ prio1' := prio1
    /\ budgetTimerStarted' := budgetTimerStarted
    /\ callerACancelled' := callerACancelled
    /\ callerBResult' := callerBResult

(*
  @type: (() => Bool);
*)
sf_cancel_caller_a ==
  sfState = SfRunning
    /\ ~callerACancelled
    /\ callerACancelled' := TRUE
    /\ sfState' := sfState
    /\ campusTime' := campusTime
    /\ trueOffset' := trueOffset
    /\ calState' := calState
    /\ calPhase' := calPhase
    /\ timedFired' := timedFired
    /\ firedAtCampus' := firedAtCampus
    /\ targetCampus' := targetCampus
    /\ pacerBusy' := pacerBusy
    /\ pacerDenied' := pacerDenied
    /\ roundOpen' := roundOpen
    /\ roundDiscovered' := roundDiscovered
    /\ noticeReady' := noticeReady
    /\ prio1' := prio1
    /\ budgetTimerStarted' := budgetTimerStarted
    /\ callerBResult' := callerBResult

(*
  @type: ((Bool) => Bool);
*)
sf_finish(ok_928) ==
  sfState = SfRunning
    /\ sfState' := (IF ok_928 THEN SfSucceeded ELSE SfFailed)
    /\ callerBResult' := (IF ok_928 THEN Passed ELSE Failed)
    /\ campusTime' := campusTime
    /\ trueOffset' := trueOffset
    /\ calState' := calState
    /\ calPhase' := calPhase
    /\ timedFired' := timedFired
    /\ firedAtCampus' := firedAtCampus
    /\ targetCampus' := targetCampus
    /\ pacerBusy' := pacerBusy
    /\ pacerDenied' := pacerDenied
    /\ roundOpen' := roundOpen
    /\ roundDiscovered' := roundDiscovered
    /\ noticeReady' := noticeReady
    /\ prio1' := prio1
    /\ budgetTimerStarted' := budgetTimerStarted
    /\ callerACancelled' := callerACancelled

(*
  @type: (() => Bool);
*)
inv_no_uncalibrated_timed_fire == timedFired => calState = Valid

(*
  @type: (() => Bool);
*)
inv_first_choices_protected ==
  budgetTimerStarted => (\A g_991 \in GROUPS: prio1[g_991] /= Pending)

(*
  @type: ((Str, Bool) => Bool);
*)
check_prio1(g_748, ok_748) ==
  LET (*
    @type: (() => (Str -> Cancelled({ tag: Str }) | Failed({ tag: Str }) | Passed({ tag: Str }) | Pending({ tag: Str })));
  *)
  nextPrio == [ prio1 EXCEPT ![g_748] = IF ok_748 THEN Passed ELSE Failed ]
  IN
  LET (*
    @type: (() => Bool);
  *)
  allSettled == \A k_680 \in GROUPS: (nextPrio)[k_680] /= Pending
  IN
  LET (*
    @type: (() => Bool);
  *)
  nextBudget == IF allSettled THEN TRUE ELSE budgetTimerStarted
  IN
  prio1[g_748] = Pending
    /\ prio1' := nextPrio
    /\ budgetTimerStarted' := nextBudget
    /\ campusTime' := campusTime
    /\ trueOffset' := trueOffset
    /\ calState' := calState
    /\ calPhase' := calPhase
    /\ timedFired' := timedFired
    /\ firedAtCampus' := firedAtCampus
    /\ targetCampus' := targetCampus
    /\ pacerBusy' := pacerBusy
    /\ pacerDenied' := pacerDenied
    /\ roundOpen' := roundOpen
    /\ roundDiscovered' := roundDiscovered
    /\ noticeReady' := noticeReady
    /\ sfState' := sfState
    /\ callerACancelled' := callerACancelled
    /\ callerBResult' := callerBResult

(*
  @type: (() => Bool);
*)
inv_all_safety ==
  inv_no_uncalibrated_timed_fire
    /\ inv_no_early_fire
    /\ inv_first_choices_protected
    /\ inv_singleflight_cancel_isolation
    /\ inv_pacer_notice_matches_open

(*
  @type: (() => Bool);
*)
step ==
  tick_clock
    \/ calibrate_ok
    \/ calibrate_reject
    \/ fire_timed
    \/ (\E r \in ROUNDS:
      pacer_open_round(r)
        \/ pacer_probe_start(r)
        \/ pacer_probe_finish(r, FALSE)
        \/ pacer_probe_finish(r, TRUE))
    \/ (\E g \in GROUPS: check_prio1(g, TRUE) \/ check_prio1(g, FALSE))
    \/ sf_start
    \/ sf_cancel_caller_a
    \/ sf_finish(TRUE)
    \/ sf_finish(FALSE)

(*
  @type: (() => Bool);
*)
q_init == init

(*
  @type: (() => Bool);
*)
q_step == step

================================================================================
