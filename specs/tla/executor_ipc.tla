----------------------------- MODULE executor_ipc -----------------------------

EXTENDS Integers, Sequences, FiniteSets, TLC, Apalache, Variants

VARIABLE
  (*
    @type: Bool;
  *)
  cancelRequested

VARIABLE
  (*
    @type: Bool;
  *)
  fallbackOnConflict

VARIABLE
  (*
    @type: Bool;
  *)
  circuitOpen

VARIABLE
  (*
    @type: Int;
  *)
  circuitEmittedCount

VARIABLE
  (*
    @type: Int;
  *)
  semUsed

VARIABLE
  (*
    @type: Seq(Int);
  *)
  seqList

VARIABLE
  (*
    @type: Int;
  *)
  nextSeq

VARIABLE
  (*
    @type: Int;
  *)
  lastReadSeq

VARIABLE
  (*
    @type: Bool;
  *)
  acked

(*
  @type: (() => Int);
*)
MAX_CANDS == 2

VARIABLE
  (*
    @type: Str;
  *)
  finishedStatus

VARIABLE
  (*
    @type: Set(Str);
  *)
  transportErrored

(*
  @type: (() => Int);
*)
GLOBAL_SEM_CAP == 2

(*
  @type: (() => Int);
*)
WARM_CAP == 2

(*
  @type: (() => Set(Str));
*)
GROUPS == { "g1", "g2" }

(*
  @type: (() => Int);
*)
MAX_WAVES == 2

VARIABLE
  (*
    @type: Int;
  *)
  warmCount

VARIABLE
  (*
    @type: Bool;
  *)
  hasCancelTombstone

VARIABLE
  (*
    @type: (Str -> { candIdx: Int, filled: Bool, stopped: Bool, wave: Int });
  *)
  groups

(*
  @type: (() => { candIdx: Int, filled: Bool, stopped: Bool, wave: Int });
*)
initGroup == [candIdx |-> 0, wave |-> 0, filled |-> FALSE, stopped |-> FALSE]

(*
  @type: (() => AuthExpired({ tag: Str }) | Busy({ tag: Str }) | Conflict({ tag: Str }) | Duplicate({ tag: Str }) | Filled({ tag: Str }) | Full({ tag: Str }) | NotOpenYet({ tag: Str }) | RateLimited({ tag: Str }) | TransportError({ tag: Str }));
*)
Filled == Variant("Filled", [tag |-> "UNIT"])

(*
  @type: (() => AuthExpired({ tag: Str }) | Busy({ tag: Str }) | Conflict({ tag: Str }) | Duplicate({ tag: Str }) | Filled({ tag: Str }) | Full({ tag: Str }) | NotOpenYet({ tag: Str }) | RateLimited({ tag: Str }) | TransportError({ tag: Str }));
*)
NotOpenYet == Variant("NotOpenYet", [tag |-> "UNIT"])

(*
  @type: (() => AuthExpired({ tag: Str }) | Busy({ tag: Str }) | Conflict({ tag: Str }) | Duplicate({ tag: Str }) | Filled({ tag: Str }) | Full({ tag: Str }) | NotOpenYet({ tag: Str }) | RateLimited({ tag: Str }) | TransportError({ tag: Str }));
*)
Full == Variant("Full", [tag |-> "UNIT"])

(*
  @type: (() => AuthExpired({ tag: Str }) | Busy({ tag: Str }) | Conflict({ tag: Str }) | Duplicate({ tag: Str }) | Filled({ tag: Str }) | Full({ tag: Str }) | NotOpenYet({ tag: Str }) | RateLimited({ tag: Str }) | TransportError({ tag: Str }));
*)
Conflict == Variant("Conflict", [tag |-> "UNIT"])

(*
  @type: (() => AuthExpired({ tag: Str }) | Busy({ tag: Str }) | Conflict({ tag: Str }) | Duplicate({ tag: Str }) | Filled({ tag: Str }) | Full({ tag: Str }) | NotOpenYet({ tag: Str }) | RateLimited({ tag: Str }) | TransportError({ tag: Str }));
*)
AuthExpired == Variant("AuthExpired", [tag |-> "UNIT"])

(*
  @type: (() => AuthExpired({ tag: Str }) | Busy({ tag: Str }) | Conflict({ tag: Str }) | Duplicate({ tag: Str }) | Filled({ tag: Str }) | Full({ tag: Str }) | NotOpenYet({ tag: Str }) | RateLimited({ tag: Str }) | TransportError({ tag: Str }));
*)
RateLimited == Variant("RateLimited", [tag |-> "UNIT"])

(*
  @type: (() => AuthExpired({ tag: Str }) | Busy({ tag: Str }) | Conflict({ tag: Str }) | Duplicate({ tag: Str }) | Filled({ tag: Str }) | Full({ tag: Str }) | NotOpenYet({ tag: Str }) | RateLimited({ tag: Str }) | TransportError({ tag: Str }));
*)
Duplicate == Variant("Duplicate", [tag |-> "UNIT"])

(*
  @type: (() => AuthExpired({ tag: Str }) | Busy({ tag: Str }) | Conflict({ tag: Str }) | Duplicate({ tag: Str }) | Filled({ tag: Str }) | Full({ tag: Str }) | NotOpenYet({ tag: Str }) | RateLimited({ tag: Str }) | TransportError({ tag: Str }));
*)
Busy == Variant("Busy", [tag |-> "UNIT"])

(*
  @type: (() => AuthExpired({ tag: Str }) | Busy({ tag: Str }) | Conflict({ tag: Str }) | Duplicate({ tag: Str }) | Filled({ tag: Str }) | Full({ tag: Str }) | NotOpenYet({ tag: Str }) | RateLimited({ tag: Str }) | TransportError({ tag: Str }));
*)
TransportError == Variant("TransportError", [tag |-> "UNIT"])

(*
  @type: (() => Active({ tag: Str }) | Evicted({ tag: Str }) | Finished({ tag: Str }) | Idle({ tag: Str }));
*)
Idle == Variant("Idle", [tag |-> "UNIT"])

(*
  @type: (() => Active({ tag: Str }) | Evicted({ tag: Str }) | Finished({ tag: Str }) | Idle({ tag: Str }));
*)
Active == Variant("Active", [tag |-> "UNIT"])

(*
  @type: (() => Active({ tag: Str }) | Evicted({ tag: Str }) | Finished({ tag: Str }) | Idle({ tag: Str }));
*)
Finished == Variant("Finished", [tag |-> "UNIT"])

(*
  @type: (() => Active({ tag: Str }) | Evicted({ tag: Str }) | Finished({ tag: Str }) | Idle({ tag: Str }));
*)
Evicted == Variant("Evicted", [tag |-> "UNIT"])

VARIABLE
  (*
    @type: Active({ tag: Str }) | Evicted({ tag: Str }) | Finished({ tag: Str }) | Idle({ tag: Str });
  *)
  state

(*
  @type: (() => Bool);
*)
inv_circuit_tripped_at_most_once == circuitEmittedCount <= 1

(*
  @type: (() => Bool);
*)
inv_semaphore_bound == semUsed >= 0 /\ semUsed <= GLOBAL_SEM_CAP

(*
  @type: (() => Bool);
*)
inv_warm_bound == warmCount >= 0 /\ warmCount <= WARM_CAP

(*
  @type: (() => Bool);
*)
inv_seq_strictly_monotonic_lossless ==
  Len(seqList) = nextSeq - 1 /\ lastReadSeq <= Len(seqList)

(*
  @type: (() => Bool);
*)
inv_evicted_after_ack == state = Evicted => acked

(*
  @type: (() => Bool);
*)
init ==
  state = Idle
    /\ warmCount = 0
    /\ hasCancelTombstone = FALSE
    /\ cancelRequested = FALSE
    /\ fallbackOnConflict = FALSE
    /\ circuitOpen = FALSE
    /\ circuitEmittedCount = 0
    /\ semUsed = 0
    /\ seqList = <<>>
    /\ nextSeq = 1
    /\ lastReadSeq = 0
    /\ acked = FALSE
    /\ finishedStatus = ""
    /\ groups = [ id__181 \in GROUPS |-> initGroup ]
    /\ transportErrored = {}

(*
  @type: (() => Bool);
*)
warm_conn ==
  state = Idle
    /\ warmCount < WARM_CAP
    /\ warmCount' := warmCount + 1
    /\ state' := state
    /\ hasCancelTombstone' := hasCancelTombstone
    /\ cancelRequested' := cancelRequested
    /\ fallbackOnConflict' := fallbackOnConflict
    /\ circuitOpen' := circuitOpen
    /\ circuitEmittedCount' := circuitEmittedCount
    /\ semUsed' := semUsed
    /\ seqList' := seqList
    /\ nextSeq' := nextSeq
    /\ lastReadSeq' := lastReadSeq
    /\ acked' := acked
    /\ finishedStatus' := finishedStatus
    /\ groups' := groups
    /\ transportErrored' := transportErrored

(*
  @type: (() => Bool);
*)
expire_warm ==
  warmCount > 0
    /\ warmCount' := warmCount - 1
    /\ state' := state
    /\ hasCancelTombstone' := hasCancelTombstone
    /\ cancelRequested' := cancelRequested
    /\ fallbackOnConflict' := fallbackOnConflict
    /\ circuitOpen' := circuitOpen
    /\ circuitEmittedCount' := circuitEmittedCount
    /\ semUsed' := semUsed
    /\ seqList' := seqList
    /\ nextSeq' := nextSeq
    /\ lastReadSeq' := lastReadSeq
    /\ acked' := acked
    /\ finishedStatus' := finishedStatus
    /\ groups' := groups
    /\ transportErrored' := transportErrored

(*
  @type: (() => Bool);
*)
cancel_job ==
  (state = Idle \/ state = Active)
    /\ (IF state = Idle
    THEN hasCancelTombstone' := TRUE /\ cancelRequested' := cancelRequested
    ELSE hasCancelTombstone' := hasCancelTombstone /\ cancelRequested' := TRUE)
    /\ state' := state
    /\ warmCount' := warmCount
    /\ fallbackOnConflict' := fallbackOnConflict
    /\ circuitOpen' := circuitOpen
    /\ circuitEmittedCount' := circuitEmittedCount
    /\ semUsed' := semUsed
    /\ seqList' := seqList
    /\ nextSeq' := nextSeq
    /\ lastReadSeq' := lastReadSeq
    /\ acked' := acked
    /\ finishedStatus' := finishedStatus
    /\ groups' := groups
    /\ transportErrored' := transportErrored

(*
  @type: ((Bool) => Bool);
*)
submit_execute(fbConflict_448) ==
  state = Idle
    /\ fallbackOnConflict' := fbConflict_448
    /\ warmCount' := 0
    /\ (IF hasCancelTombstone
    THEN state' := Finished
      /\ finishedStatus' := "cancelled"
      /\ cancelRequested' := TRUE
      /\ semUsed' := 0
      /\ seqList' := Append(seqList, nextSeq)
      /\ nextSeq' := nextSeq + 1
    ELSE state' := Active
      /\ finishedStatus' := ""
      /\ cancelRequested' := FALSE
      /\ semUsed'
        := (IF Cardinality((GROUPS)) < GLOBAL_SEM_CAP
        THEN Cardinality((GROUPS))
        ELSE GLOBAL_SEM_CAP)
      /\ seqList' := seqList
      /\ nextSeq' := nextSeq)
    /\ hasCancelTombstone' := hasCancelTombstone
    /\ circuitOpen' := circuitOpen
    /\ circuitEmittedCount' := circuitEmittedCount
    /\ lastReadSeq' := lastReadSeq
    /\ acked' := acked
    /\ groups' := groups
    /\ transportErrored' := transportErrored

(*
  @type: (() => Bool);
*)
stream_next_event ==
  (state = Active \/ state = Finished)
    /\ lastReadSeq < Len(seqList)
    /\ lastReadSeq' := lastReadSeq + 1
    /\ state' := state
    /\ warmCount' := warmCount
    /\ hasCancelTombstone' := hasCancelTombstone
    /\ cancelRequested' := cancelRequested
    /\ fallbackOnConflict' := fallbackOnConflict
    /\ circuitOpen' := circuitOpen
    /\ circuitEmittedCount' := circuitEmittedCount
    /\ semUsed' := semUsed
    /\ seqList' := seqList
    /\ nextSeq' := nextSeq
    /\ acked' := acked
    /\ finishedStatus' := finishedStatus
    /\ groups' := groups
    /\ transportErrored' := transportErrored

(*
  @type: (() => Bool);
*)
ack_job ==
  state = Finished
    /\ lastReadSeq = Len(seqList)
    /\ ~acked
    /\ acked' := TRUE
    /\ state' := Evicted
    /\ warmCount' := warmCount
    /\ hasCancelTombstone' := hasCancelTombstone
    /\ cancelRequested' := cancelRequested
    /\ fallbackOnConflict' := fallbackOnConflict
    /\ circuitOpen' := circuitOpen
    /\ circuitEmittedCount' := circuitEmittedCount
    /\ semUsed' := semUsed
    /\ seqList' := seqList
    /\ nextSeq' := nextSeq
    /\ lastReadSeq' := lastReadSeq
    /\ finishedStatus' := finishedStatus
    /\ groups' := groups
    /\ transportErrored' := transportErrored

(*
  @type: (() => Bool);
*)
inv_status_matches_fills ==
  LET (*
    @type: (() => Int);
  *)
  filledCount == Cardinality({ g_1007 \in GROUPS: groups[g_1007]["filled"] })
  IN
  state = Finished \/ state = Evicted
    => (IF filledCount = Cardinality((GROUPS))
    THEN finishedStatus = "succeeded"
    ELSE IF filledCount > 0
    THEN finishedStatus = "partial"
    ELSE IF cancelRequested
    THEN finishedStatus = "cancelled"
    ELSE finishedStatus = "failed")

(*
  @type: ((Str, AuthExpired({ tag: Str }) | Busy({ tag: Str }) | Conflict({ tag: Str }) | Duplicate({ tag: Str }) | Filled({ tag: Str }) | Full({ tag: Str }) | NotOpenYet({ tag: Str }) | RateLimited({ tag: Str }) | TransportError({ tag: Str })) => Bool);
*)
fire_wave(g_702, outcome_702) ==
  LET (*
    @type: (() => { candIdx: Int, filled: Bool, stopped: Bool, wave: Int });
  *)
  gs == groups[g_702]
  IN
  LET (*
    @type: (() => Str);
  *)
  candKey ==
    IF g_702 = "g1"
    THEN IF (gs)["candIdx"] = 0 THEN "g1c0" ELSE "g1c1"
    ELSE IF (gs)["candIdx"] = 0 THEN "g2c0" ELSE "g2c1"
  IN
  LET (*
    @type: (() => Bool);
  *)
  nextCircuit ==
    (circuitOpen \/ outcome_702 = AuthExpired) \/ outcome_702 = RateLimited
  IN
  LET (*
    @type: (() => Bool);
  *)
  emitCircuit ==
    ~circuitOpen /\ (outcome_702 = AuthExpired \/ outcome_702 = RateLimited)
  IN
  LET (*
    @type: (() => { candIdx: Int, filled: Bool, stopped: Bool, wave: Int });
  *)
  updatedGroup ==
    IF outcome_702 = Filled
    THEN [
      [ [ (gs) EXCEPT !["filled"] = TRUE ] EXCEPT !["stopped"] = TRUE ] EXCEPT
        !["wave"] = (gs)["wave"] + 1
    ]
    ELSE IF outcome_702 = NotOpenYet
    THEN IF (gs)["wave"] + 1 >= MAX_WAVES
    THEN [
      [ (gs) EXCEPT !["stopped"] = TRUE ] EXCEPT
        !["wave"] = (gs)["wave"] + 1
    ]
    ELSE [ (gs) EXCEPT !["wave"] = (gs)["wave"] + 1 ]
    ELSE IF outcome_702 = Full \/ (outcome_702 = Conflict /\ fallbackOnConflict)
    THEN IF (gs)["candIdx"] + 1 < MAX_CANDS
    THEN [
      [ (gs) EXCEPT !["candIdx"] = (gs)["candIdx"] + 1 ] EXCEPT
        !["wave"] = 0
    ]
    ELSE [
      [ (gs) EXCEPT !["stopped"] = TRUE ] EXCEPT
        !["wave"] = (gs)["wave"] + 1
    ]
    ELSE [
      [ (gs) EXCEPT !["stopped"] = TRUE ] EXCEPT
        !["wave"] = (gs)["wave"] + 1
    ]
  IN
  state = Active
    /\ ~circuitOpen
    /\ ~cancelRequested
    /\ ~((gs)["stopped"])
    /\ ~((gs)["filled"])
    /\ ~(candKey \in transportErrored)
    /\ (gs)["wave"] < MAX_WAVES
    /\ (gs)["candIdx"] < MAX_CANDS
    /\ groups' := [ groups EXCEPT ![g_702] = updatedGroup ]
    /\ circuitOpen' := nextCircuit
    /\ circuitEmittedCount'
      := (IF emitCircuit THEN circuitEmittedCount + 1 ELSE circuitEmittedCount)
    /\ transportErrored'
      := (IF outcome_702 = TransportError
      THEN transportErrored \union {(candKey)}
      ELSE transportErrored)
    /\ seqList' := Append(seqList, nextSeq)
    /\ nextSeq' := nextSeq + 1
    /\ state' := state
    /\ warmCount' := warmCount
    /\ hasCancelTombstone' := hasCancelTombstone
    /\ cancelRequested' := cancelRequested
    /\ fallbackOnConflict' := fallbackOnConflict
    /\ semUsed' := semUsed
    /\ lastReadSeq' := lastReadSeq
    /\ acked' := acked
    /\ finishedStatus' := finishedStatus

(*
  @type: (() => Bool);
*)
complete_job ==
  LET (*
    @type: (() => Bool);
  *)
  allDone == \A g_711 \in GROUPS: groups[g_711]["stopped"]
  IN
  LET (*
    @type: (() => Int);
  *)
  filledCount == Cardinality({ g_721 \in GROUPS: groups[g_721]["filled"] })
  IN
  LET (*
    @type: (() => Str);
  *)
  status ==
    IF filledCount = Cardinality((GROUPS))
    THEN "succeeded"
    ELSE IF filledCount > 0
    THEN "partial"
    ELSE IF cancelRequested THEN "cancelled" ELSE "failed"
  IN
  state = Active
    /\ ((allDone \/ circuitOpen) \/ cancelRequested)
    /\ state' := Finished
    /\ finishedStatus' := status
    /\ semUsed' := 0
    /\ seqList' := Append(seqList, nextSeq)
    /\ nextSeq' := nextSeq + 1
    /\ warmCount' := warmCount
    /\ hasCancelTombstone' := hasCancelTombstone
    /\ cancelRequested' := cancelRequested
    /\ fallbackOnConflict' := fallbackOnConflict
    /\ circuitOpen' := circuitOpen
    /\ circuitEmittedCount' := circuitEmittedCount
    /\ lastReadSeq' := lastReadSeq
    /\ acked' := acked
    /\ groups' := groups
    /\ transportErrored' := transportErrored

(*
  @type: (() => Bool);
*)
inv_all_safety ==
  inv_circuit_tripped_at_most_once
    /\ inv_semaphore_bound
    /\ inv_warm_bound
    /\ inv_seq_strictly_monotonic_lossless
    /\ inv_status_matches_fills
    /\ inv_evicted_after_ack

(*
  @type: (() => Bool);
*)
step ==
  warm_conn
    \/ expire_warm
    \/ cancel_job
    \/ submit_execute(FALSE)
    \/ submit_execute(TRUE)
    \/ (\E g \in GROUPS:
      fire_wave(g, (Filled))
        \/ fire_wave(g, (NotOpenYet))
        \/ fire_wave(g, (Full))
        \/ fire_wave(g, (Conflict))
        \/ fire_wave(g, (AuthExpired))
        \/ fire_wave(g, (RateLimited))
        \/ fire_wave(g, (Duplicate))
        \/ fire_wave(g, (Busy))
        \/ fire_wave(g, (TransportError)))
    \/ complete_job
    \/ stream_next_event
    \/ ack_job

(*
  @type: (() => Bool);
*)
q_init == init

(*
  @type: (() => Bool);
*)
q_step == step

================================================================================
