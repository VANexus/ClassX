----------------------------- MODULE job_lifecycle -----------------------------

EXTENDS Integers, Sequences, FiniteSets, TLC, Apalache, Variants

VARIABLE
  (*
    @type: Int;
  *)
  globalRound

VARIABLE
  (*
    @type: Int;
  *)
  globalFireAt

VARIABLE
  (*
    @type: Bool;
  *)
  controlAlive

VARIABLE
  (*
    @type: Str;
  *)
  lastAction

(*
  @type: (() => Set(Str));
*)
JOBS == { "j1", "j2" }

(*
  @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
*)
Draft == Variant("Draft", [tag |-> "UNIT"])

(*
  @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
*)
Armed == Variant("Armed", [tag |-> "UNIT"])

(*
  @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
*)
RunningPreflight == Variant("RunningPreflight", [tag |-> "UNIT"])

(*
  @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
*)
RunningDispatched == Variant("RunningDispatched", [tag |-> "UNIT"])

(*
  @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
*)
Reconciling == Variant("Reconciling", [tag |-> "UNIT"])

(*
  @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
*)
Succeeded == Variant("Succeeded", [tag |-> "UNIT"])

(*
  @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
*)
Partial == Variant("Partial", [tag |-> "UNIT"])

(*
  @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
*)
Failed == Variant("Failed", [tag |-> "UNIT"])

(*
  @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
*)
Cancelled == Variant("Cancelled", [tag |-> "UNIT"])

(*
  @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
*)
Archived == Variant("Archived", [tag |-> "UNIT"])

(*
  @type: (() => Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }));
*)
Scheduled == Variant("Scheduled", [tag |-> "UNIT"])

(*
  @type: (() => Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }));
*)
WatchSingle == Variant("WatchSingle", [tag |-> "UNIT"])

(*
  @type: (() => Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }));
*)
WatchContinuous == Variant("WatchContinuous", [tag |-> "UNIT"])

(*
  @type: (() => Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }));
*)
Manual == Variant("Manual", [tag |-> "UNIT"])

VARIABLE
  (*
    @type: (Str -> { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
  *)
  jobs

(*
  @type: ((Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str })) => Bool);
*)
isTerminal(s_136) ==
  (((s_136 = Succeeded \/ s_136 = Partial) \/ s_136 = Failed)
      \/ s_136 = Cancelled)
    \/ s_136 = Archived

(*
  @type: ((Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), Int, Int, Bool) => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
*)
initialJob(m_186, r_186, f_186, personal_186) ==
  [status |-> Draft,
    mode |-> m_186,
    personal |-> personal_186,
    round |-> r_186,
    fireAt |-> f_186,
    runId |-> 0,
    dispatched |-> FALSE,
    attemptCount |-> 0,
    filledGroups |-> 0,
    totalGroups |-> 2,
    pendingTargets |-> 2,
    uncertainOutcome |-> FALSE,
    reconciled |-> FALSE,
    engineActive |-> FALSE,
    engineFinished |-> FALSE,
    engineAcked |-> FALSE,
    cancelRequested |-> FALSE,
    lastReason |-> "",
    deleted |-> FALSE]

(*
  @type: (({ attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool }, Bool, Bool) => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
*)
settledStatus(j_218, cancelled_218, circuitFailed_218) ==
  IF j_218["filledGroups"] = j_218["totalGroups"]
  THEN Succeeded
  ELSE IF j_218["filledGroups"] > 0
  THEN Partial
  ELSE IF cancelled_218
  THEN Cancelled
  ELSE IF circuitFailed_218 THEN Failed ELSE Failed

(*
  @type: (() => Bool);
*)
control_crash ==
  controlAlive
    /\ controlAlive' := FALSE
    /\ jobs' := jobs
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ lastAction' := "crash"

(*
  @type: (() => Bool);
*)
inv_no_orphaned_running_after_recovery ==
  controlAlive /\ lastAction = "recover"
    => (\A id_1590 \in JOBS: jobs[id_1590]["status"] /= RunningPreflight)

(*
  @type: (() => Bool);
*)
live_dispatched_eventually_reconciled_and_acked ==
  [](\A id_1762 \in JOBS:
    jobs[id_1762]["engineFinished"] /\ ~(jobs[id_1762]["engineAcked"])
      => <>(jobs[id_1762]["engineAcked"]))

(*
  @type: ((Str) => Bool);
*)
delete_job(id_1051) ==
  LET (*
    @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
  *)
  j == jobs[id_1051]
  IN
  controlAlive
    /\ ~((j)["deleted"])
    /\ ~((j)["dispatched"])
    /\ (j)["runId"] = 0
    /\ (j)["filledGroups"] = 0
    /\ (j)["attemptCount"] = 0
    /\ (((j)["status"] = Draft \/ (j)["status"] = Cancelled)
      \/ (j)["status"] = Failed)
    /\ jobs' := [ jobs EXCEPT ![id_1051] = [ (j) EXCEPT !["deleted"] = TRUE ] ]
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ controlAlive' := controlAlive
    /\ lastAction' := "delete"

(*
  @type: ((Int, Int) => Bool);
*)
admin_change_round(newRound_1205, newFireAt_1205) ==
  controlAlive
    /\ (newRound_1205 >= 2 /\ newRound_1205 <= 5)
    /\ newRound_1205 /= globalRound
    /\ globalRound' := newRound_1205
    /\ globalFireAt' := newFireAt_1205
    /\ jobs'
      := [
        id_1194 \in JOBS |->
          LET (*
            @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
          *)
          j == jobs[id_1194]
          IN
          IF ((~((j)["deleted"]) /\ ~((j)["personal"]))
              /\ (j)["mode"] = Scheduled)
            /\ (j)["status"] = Armed
          THEN [
            [
              [ (j) EXCEPT !["status"] = Draft ] EXCEPT
                !["round"] = newRound_1205
            ] EXCEPT
              !["fireAt"] = newFireAt_1205
          ]
          ELSE IF ((~((j)["deleted"]) /\ ~((j)["personal"]))
              /\ (j)["mode"] = Scheduled)
            /\ (j)["status"] = Draft
          THEN [
            [ (j) EXCEPT !["round"] = newRound_1205 ] EXCEPT
              !["fireAt"] = newFireAt_1205
          ]
          ELSE j
      ]
    /\ controlAlive' := controlAlive
    /\ lastAction' := "admin_change_round"

(*
  @type: ((Str) => Bool);
*)
watch_rearm(id_1415) ==
  LET (*
    @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
  *)
  j == jobs[id_1415]
  IN
  controlAlive
    /\ ~((j)["deleted"])
    /\ (j)["mode"] = WatchContinuous
    /\ ((j)["status"] = Failed \/ (j)["status"] = Partial)
    /\ ~((j)["engineActive"])
    /\ ((j)["engineAcked"] \/ ~((j)["dispatched"]))
    /\ (j)["filledGroups"] < (j)["totalGroups"]
    /\ (j)["lastReason"] /= "circuit_tripped"
    /\ jobs'
      := [
        jobs EXCEPT
          ![id_1415] =
            [
              [
                [
                  [
                    [
                      [
                        [
                          [
                            [
                              [ (j) EXCEPT !["status"] = Armed ] EXCEPT
                                !["dispatched"] = FALSE
                            ] EXCEPT
                              !["attemptCount"] = 0
                          ] EXCEPT
                            !["pendingTargets"] =
                              (j)["totalGroups"] - (j)["filledGroups"]
                        ] EXCEPT
                          !["uncertainOutcome"] = FALSE
                      ] EXCEPT
                        !["reconciled"] = FALSE
                    ] EXCEPT
                      !["engineFinished"] = FALSE
                  ] EXCEPT
                    !["engineAcked"] = FALSE
                ] EXCEPT
                  !["cancelRequested"] = FALSE
              ] EXCEPT
                !["lastReason"] = ""
            ]
      ]
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ controlAlive' := controlAlive
    /\ lastAction' := "watch_rearm"

(*
  @type: (() => Bool);
*)
inv_no_delete_active_or_dispatched ==
  \A id_1500 \in JOBS:
    LET (*
      @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
    *)
    j == jobs[id_1500]
    IN
    (j)["deleted"]
      => (~((j)["dispatched"]) /\ (j)["attemptCount"] = 0)
        /\ ~((j)["engineActive"])

(*
  @type: (() => Bool);
*)
inv_at_most_once_dispatch ==
  \A id_1533 \in JOBS:
    LET (*
      @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
    *)
    j == jobs[id_1533]
    IN
    ((j)["status"] = Draft \/ (j)["status"] = Armed)
      \/ (j)["status"] = RunningPreflight
      => ~((j)["dispatched"])

(*
  @type: (() => Bool);
*)
inv_terminal_targets_settled ==
  \A id_1625 \in JOBS:
    LET (*
      @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
    *)
    j == jobs[id_1625]
    IN
    ((j)["status"] = Succeeded \/ (j)["status"] = Partial)
      \/ (j)["status"] = Reconciling
      => (j)["pendingTargets"] = 0

(*
  @type: (() => Bool);
*)
inv_uncertain_outcomes_reconciled ==
  \A id_1656 \in JOBS:
    LET (*
      @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
    *)
    j == jobs[id_1656]
    IN
    (j)["status"] = Succeeded \/ (j)["status"] = Partial
      => ~((j)["uncertainOutcome"]) \/ (j)["reconciled"]

(*
  @type: (() => Bool);
*)
inv_cancel_linearizable ==
  \A id_1683 \in JOBS:
    LET (*
      @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
    *)
    j == jobs[id_1683]
    IN
    (j)["status"] = Cancelled
      => ~((j)["engineActive"]) /\ (j)["filledGroups"] = 0

(*
  @type: (() => Bool);
*)
inv_settings_change_disarms_global ==
  \A id_1727 \in JOBS:
    LET (*
      @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
    *)
    j == jobs[id_1727]
    IN
    ((~((j)["deleted"]) /\ ~((j)["personal"])) /\ (j)["mode"] = Scheduled)
      /\ (j)["status"] = Armed
      => (j)["round"] = globalRound /\ (j)["fireAt"] = globalFireAt

(*
  @type: ((Str) => Bool);
*)
arm_job(id_319) ==
  LET (*
    @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
  *)
  j == jobs[id_319]
  IN
  controlAlive
    /\ ~((j)["deleted"])
    /\ (j)["status"] = Draft
    /\ ~((j)["dispatched"])
    /\ (j)["attemptCount"] = 0
    /\ (j)["pendingTargets"] > 0
    /\ ((j)["mode"] /= Scheduled \/ (j)["fireAt"] > 0)
    /\ jobs'
      := [
        jobs EXCEPT
          ![id_319] =
            [ [ (j) EXCEPT !["status"] = Armed ] EXCEPT !["lastReason"] = "" ]
      ]
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ controlAlive' := controlAlive
    /\ lastAction' := "arm"

(*
  @type: ((Str) => Bool);
*)
disarm_job(id_361) ==
  LET (*
    @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
  *)
  j == jobs[id_361]
  IN
  controlAlive
    /\ ~((j)["deleted"])
    /\ (j)["status"] = Armed
    /\ jobs' := [ jobs EXCEPT ![id_361] = [ (j) EXCEPT !["status"] = Draft ] ]
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ controlAlive' := controlAlive
    /\ lastAction' := "disarm"

(*
  @type: ((Str) => Bool);
*)
claim_job(id_442) ==
  LET (*
    @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
  *)
  j == jobs[id_442]
  IN
  controlAlive
    /\ ~((j)["deleted"])
    /\ ((j)["status"] = Armed \/ ((j)["mode"] = Manual /\ (j)["status"] = Draft))
    /\ ~((j)["dispatched"])
    /\ (j)["attemptCount"] = 0
    /\ (j)["pendingTargets"] > 0
    /\ jobs'
      := [
        jobs EXCEPT
          ![id_442] =
            [
              [
                [
                  [ (j) EXCEPT !["status"] = RunningPreflight ] EXCEPT
                    !["runId"] = (j)["runId"] + 1
                ] EXCEPT
                  !["cancelRequested"] = FALSE
              ] EXCEPT
                !["lastReason"] = ""
            ]
      ]
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ controlAlive' := controlAlive
    /\ lastAction' := "claim"

(*
  @type: ((Str) => Bool);
*)
dispatch_to_engine(id_582) ==
  LET (*
    @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
  *)
  j == jobs[id_582]
  IN
  controlAlive
    /\ (j)["status"] = RunningPreflight
    /\ ~((j)["dispatched"])
    /\ ~((j)["cancelRequested"])
    /\ jobs'
      := [
        jobs EXCEPT
          ![id_582] =
            [
              [
                [
                  [
                    [ (j) EXCEPT !["status"] = RunningDispatched ] EXCEPT
                      !["dispatched"] = TRUE
                  ] EXCEPT
                    !["engineActive"] = TRUE
                ] EXCEPT
                  !["engineFinished"] = FALSE
              ] EXCEPT
                !["engineAcked"] = FALSE
            ]
      ]
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ controlAlive' := controlAlive
    /\ lastAction' := "dispatch"

(*
  @type: ((Str, Bool, Bool) => Bool);
*)
engine_attempt(id_683, filled_683, uncertain_683) ==
  LET (*
    @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
  *)
  j == jobs[id_683]
  IN
  LET (*
    @type: (() => Int);
  *)
  newFilled ==
    IF filled_683 /\ (j)["filledGroups"] < (j)["totalGroups"]
    THEN (j)["filledGroups"] + 1
    ELSE (j)["filledGroups"]
  IN
  LET (*
    @type: (() => Int);
  *)
  newPending ==
    IF (j)["pendingTargets"] > 0 THEN (j)["pendingTargets"] - 1 ELSE 0
  IN
  (j)["engineActive"]
    /\ ~((j)["engineFinished"])
    /\ (j)["pendingTargets"] > 0
    /\ jobs'
      := [
        jobs EXCEPT
          ![id_683] =
            [
              [
                [
                  [ (j) EXCEPT !["attemptCount"] = (j)["attemptCount"] + 1 ] EXCEPT
                    !["filledGroups"] = newFilled
                ] EXCEPT
                  !["pendingTargets"] = newPending
              ] EXCEPT
                !["uncertainOutcome"] =
                  ((j)["uncertainOutcome"] \/ filled_683) \/ uncertain_683
            ]
      ]
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ controlAlive' := controlAlive
    /\ lastAction' := "attempt"

(*
  @type: (() => Bool);
*)
init ==
  jobs
      = SetAsFun({ <<"j1", (initialJob((Scheduled), 4, 10, FALSE))>>,
        <<"j2", (initialJob((WatchContinuous), 4, 0, TRUE))>> })
    /\ globalRound = 4
    /\ globalFireAt = 10
    /\ controlAlive = TRUE
    /\ lastAction = "init"

(*
  @type: ((Str) => Bool);
*)
archive_job(id_1101) ==
  LET (*
    @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
  *)
  j == jobs[id_1101]
  IN
  controlAlive
    /\ ~((j)["deleted"])
    /\ isTerminal((j)["status"])
    /\ (j)["status"] /= Archived
    /\ ~((j)["engineActive"])
    /\ jobs'
      := [ jobs EXCEPT ![id_1101] = [ (j) EXCEPT !["status"] = Archived ] ]
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ controlAlive' := controlAlive
    /\ lastAction' := "archive"

(*
  @type: (() => Bool);
*)
control_recover ==
  ~controlAlive
    /\ controlAlive' := TRUE
    /\ jobs'
      := [
        id_1292 \in JOBS |->
          LET (*
            @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
          *)
          j == jobs[id_1292]
          IN
          IF (j)["status"] = RunningPreflight
          THEN [
            [
              [
                (j) EXCEPT
                  !["status"] =
                    IF (j)["filledGroups"] > 0
                    THEN settledStatus((j), (j)["cancelRequested"], TRUE)
                    ELSE Failed
              ] EXCEPT
                !["pendingTargets"] =
                  IF (j)["filledGroups"] > 0 THEN 0 ELSE (j)["pendingTargets"]
            ] EXCEPT
              !["lastReason"] = "orphan_preflight_recovered"
          ]
          ELSE IF (j)["status"] = RunningDispatched /\ (j)["engineFinished"]
          THEN [
            [ (j) EXCEPT !["status"] = Reconciling ] EXCEPT
              !["pendingTargets"] = 0
          ]
          ELSE j
      ]
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ lastAction' := "recover"

(*
  @type: (() => Bool);
*)
inv_partial_never_masked ==
  \A id_1572 \in JOBS:
    LET (*
      @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
    *)
    j == jobs[id_1572]
    IN
    (isTerminal((j)["status"]) /\ (j)["status"] /= Archived)
      /\ (j)["filledGroups"] > 0
      => (j)["status"] = Succeeded \/ (j)["status"] = Partial

(*
  @type: ((Str) => Bool);
*)
preflight_fail(id_524) ==
  LET (*
    @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
  *)
  j == jobs[id_524]
  IN
  LET (*
    @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
  *)
  nextSt ==
    IF (j)["filledGroups"] > 0
    THEN settledStatus((j), (j)["cancelRequested"], TRUE)
    ELSE IF (j)["cancelRequested"] THEN Cancelled ELSE Failed
  IN
  controlAlive
    /\ (j)["status"] = RunningPreflight
    /\ ~((j)["dispatched"])
    /\ jobs'
      := [
        jobs EXCEPT
          ![id_524] =
            [
              [
                [ (j) EXCEPT !["status"] = nextSt ] EXCEPT
                  !["pendingTargets"] =
                    IF (j)["filledGroups"] > 0 THEN 0 ELSE (j)["pendingTargets"]
              ] EXCEPT
                !["lastReason"] =
                  IF (j)["cancelRequested"]
                  THEN "cancelled"
                  ELSE "preflight_failed"
            ]
      ]
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ controlAlive' := controlAlive
    /\ lastAction' := "preflight_fail"

(*
  @type: ((Str) => Bool);
*)
reconcile_and_ack(id_856) ==
  LET (*
    @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
  *)
  j == jobs[id_856]
  IN
  LET (*
    @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
  *)
  finalSt ==
    settledStatus((j), (j)["cancelRequested"], ((j)["lastReason"]
      = "circuit_tripped"))
  IN
  controlAlive
    /\ (j)["engineFinished"]
    /\ ~((j)["engineAcked"])
    /\ (((j)["status"] = Reconciling \/ (j)["status"] = RunningDispatched)
      \/ isTerminal((j)["status"]))
    /\ jobs'
      := [
        jobs EXCEPT
          ![id_856] =
            [
              [
                [
                  [
                    (j) EXCEPT
                      !["status"] =
                        IF (j)["status"] = Archived THEN Archived ELSE finalSt
                  ] EXCEPT
                    !["pendingTargets"] = 0
                ] EXCEPT
                  !["reconciled"] = TRUE
              ] EXCEPT
                !["engineAcked"] = TRUE
            ]
      ]
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ controlAlive' := controlAlive
    /\ lastAction' := "reconcile_ack"

(*
  @type: ((Str, Str) => Bool);
*)
cancel_job(id_978, reason_978) ==
  LET (*
    @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
  *)
  j == jobs[id_978]
  IN
  LET (*
    @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
  *)
  preDispatchSt ==
    IF (j)["filledGroups"] > 0
    THEN settledStatus((j), TRUE, FALSE)
    ELSE Cancelled
  IN
  LET (*
    @type: (() => Int);
  *)
  preDispatchPending ==
    IF (j)["filledGroups"] > 0 THEN 0 ELSE (j)["pendingTargets"]
  IN
  controlAlive
    /\ ~((j)["deleted"])
    /\ (((j)["status"] = Armed \/ (j)["status"] = RunningPreflight)
      \/ (j)["status"] = RunningDispatched)
    /\ jobs'
      := [
        jobs EXCEPT
          ![id_978] =
            IF (j)["status"] = Armed
            THEN [
              [
                [
                  [ (j) EXCEPT !["status"] = preDispatchSt ] EXCEPT
                    !["pendingTargets"] = preDispatchPending
                ] EXCEPT
                  !["cancelRequested"] = TRUE
              ] EXCEPT
                !["lastReason"] = reason_978
            ]
            ELSE IF (j)["status"] = RunningPreflight
            THEN [
              [
                [
                  [ (j) EXCEPT !["status"] = preDispatchSt ] EXCEPT
                    !["pendingTargets"] = preDispatchPending
                ] EXCEPT
                  !["cancelRequested"] = TRUE
              ] EXCEPT
                !["lastReason"] = reason_978
            ]
            ELSE [
              [ (j) EXCEPT !["cancelRequested"] = TRUE ] EXCEPT
                !["lastReason"] = reason_978
            ]
      ]
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ controlAlive' := controlAlive
    /\ lastAction' := "cancel"

(*
  @type: ((Str, Bool) => Bool);
*)
engine_finish(id_772, circuitFailed_772) ==
  LET (*
    @type: (() => { attemptCount: Int, cancelRequested: Bool, deleted: Bool, dispatched: Bool, engineAcked: Bool, engineActive: Bool, engineFinished: Bool, filledGroups: Int, fireAt: Int, lastReason: Str, mode: Manual({ tag: Str }) | Scheduled({ tag: Str }) | WatchContinuous({ tag: Str }) | WatchSingle({ tag: Str }), pendingTargets: Int, personal: Bool, reconciled: Bool, round: Int, runId: Int, status: Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }), totalGroups: Int, uncertainOutcome: Bool });
  *)
  j == jobs[id_772]
  IN
  LET (*@type: (() => Bool); *) needReconcile == (j)["uncertainOutcome"] IN
  LET (*
    @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
  *)
  finalSt == settledStatus((j), (j)["cancelRequested"], circuitFailed_772)
  IN
  LET (*
    @type: (() => Archived({ tag: Str }) | Armed({ tag: Str }) | Cancelled({ tag: Str }) | Draft({ tag: Str }) | Failed({ tag: Str }) | Partial({ tag: Str }) | Reconciling({ tag: Str }) | RunningDispatched({ tag: Str }) | RunningPreflight({ tag: Str }) | Succeeded({ tag: Str }));
  *)
  nextSt ==
    IF ~controlAlive
    THEN (j)["status"]
    ELSE IF needReconcile THEN Reconciling ELSE finalSt
  IN
  (j)["engineActive"]
    /\ ~((j)["engineFinished"])
    /\ jobs'
      := [
        jobs EXCEPT
          ![id_772] =
            [
              [
                [
                  [
                    [ (j) EXCEPT !["status"] = nextSt ] EXCEPT
                      !["engineActive"] = FALSE
                  ] EXCEPT
                    !["engineFinished"] = TRUE
                ] EXCEPT
                  !["pendingTargets"] = 0
              ] EXCEPT
                !["lastReason"] =
                  IF circuitFailed_772 /\ (j)["filledGroups"] = 0
                  THEN "circuit_tripped"
                  ELSE (j)["lastReason"]
            ]
      ]
    /\ globalRound' := globalRound
    /\ globalFireAt' := globalFireAt
    /\ controlAlive' := controlAlive
    /\ lastAction' := "engine_finish"

(*
  @type: (() => Bool);
*)
inv_all_safety ==
  inv_no_delete_active_or_dispatched
    /\ inv_at_most_once_dispatch
    /\ inv_partial_never_masked
    /\ inv_no_orphaned_running_after_recovery
    /\ inv_terminal_targets_settled
    /\ inv_uncertain_outcomes_reconciled
    /\ inv_cancel_linearizable
    /\ inv_settings_change_disarms_global

(*
  @type: (() => Bool);
*)
step ==
  (\E id \in JOBS:
      arm_job(id)
        \/ disarm_job(id)
        \/ claim_job(id)
        \/ preflight_fail(id)
        \/ dispatch_to_engine(id)
        \/ engine_attempt(id, TRUE, FALSE)
        \/ engine_attempt(id, FALSE, TRUE)
        \/ engine_attempt(id, FALSE, FALSE)
        \/ engine_finish(id, FALSE)
        \/ engine_finish(id, TRUE)
        \/ reconcile_and_ack(id)
        \/ cancel_job(id, "user_cancelled")
        \/ delete_job(id)
        \/ archive_job(id)
        \/ watch_rearm(id))
    \/ admin_change_round((IF globalRound = 4 THEN 5 ELSE 4), 20)
    \/ control_crash
    \/ control_recover

(*
  @type: (() => Bool);
*)
q_init == init

(*
  @type: (() => Bool);
*)
q_step == step

================================================================================
