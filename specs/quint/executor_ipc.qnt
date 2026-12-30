// -*- mode: Quint; -*-
// SOCL-X Formal Spec 2: Rust Execution Engine /v3 IPC (Warm Pool, Tombstones, Lossless Seq, Ack Eviction)
module executor_ipc {
  pure val GROUPS: Set[str] = Set("g1", "g2")
  pure val MAX_WAVES: int = 2
  pure val MAX_CANDS: int = 2
  pure val GLOBAL_SEM_CAP: int = 2
  pure val WARM_CAP: int = 2

  type Outcome =
    | Filled
    | NotOpenYet
    | Full
    | Conflict
    | AuthExpired
    | RateLimited
    | Duplicate
    | Busy
    | TransportError

  type EngineState = Idle | Active | Finished | Evicted

  type GroupState = {
    candIdx: int,
    wave: int,
    filled: bool,
    stopped: bool,
  }

  var state: EngineState
  var warmCount: int
  var hasCancelTombstone: bool
  var cancelRequested: bool
  var fallbackOnConflict: bool
  var circuitOpen: bool
  var circuitEmittedCount: int
  var semUsed: int
  var seqList: List[int]
  var nextSeq: int
  var lastReadSeq: int
  var acked: bool
  var finishedStatus: str
  var groups: str -> GroupState
  var transportErrored: Set[str]

  pure def initGroup: GroupState = {
    candIdx: 0,
    wave: 0,
    filled: false,
    stopped: false,
  }

  action init = all {
    state' = Idle,
    warmCount' = 0,
    hasCancelTombstone' = false,
    cancelRequested' = false,
    fallbackOnConflict' = false,
    circuitOpen' = false,
    circuitEmittedCount' = 0,
    semUsed' = 0,
    seqList' = List(),
    nextSeq' = 1,
    lastReadSeq' = 0,
    acked' = false,
    finishedStatus' = "",
    groups' = GROUPS.mapBy(_ => initGroup),
    transportErrored' = Set(),
  }

  action warm_conn = all {
    state == Idle,
    warmCount < WARM_CAP,
    warmCount' = warmCount + 1,
    state' = state,
    hasCancelTombstone' = hasCancelTombstone,
    cancelRequested' = cancelRequested,
    fallbackOnConflict' = fallbackOnConflict,
    circuitOpen' = circuitOpen,
    circuitEmittedCount' = circuitEmittedCount,
    semUsed' = semUsed,
    seqList' = seqList,
    nextSeq' = nextSeq,
    lastReadSeq' = lastReadSeq,
    acked' = acked,
    finishedStatus' = finishedStatus,
    groups' = groups,
    transportErrored' = transportErrored,
  }

  action expire_warm = all {
    warmCount > 0,
    warmCount' = warmCount - 1,
    state' = state,
    hasCancelTombstone' = hasCancelTombstone,
    cancelRequested' = cancelRequested,
    fallbackOnConflict' = fallbackOnConflict,
    circuitOpen' = circuitOpen,
    circuitEmittedCount' = circuitEmittedCount,
    semUsed' = semUsed,
    seqList' = seqList,
    nextSeq' = nextSeq,
    lastReadSeq' = lastReadSeq,
    acked' = acked,
    finishedStatus' = finishedStatus,
    groups' = groups,
    transportErrored' = transportErrored,
  }

  // Cancel before execute inserts a tombstone; cancel during marks token cancelled
  action cancel_job = all {
    state == Idle or state == Active,
    if (state == Idle) all {
      hasCancelTombstone' = true,
      cancelRequested' = cancelRequested,
    } else all {
      hasCancelTombstone' = hasCancelTombstone,
      cancelRequested' = true,
    },
    state' = state,
    warmCount' = warmCount,
    fallbackOnConflict' = fallbackOnConflict,
    circuitOpen' = circuitOpen,
    circuitEmittedCount' = circuitEmittedCount,
    semUsed' = semUsed,
    seqList' = seqList,
    nextSeq' = nextSeq,
    lastReadSeq' = lastReadSeq,
    acked' = acked,
    finishedStatus' = finishedStatus,
    groups' = groups,
    transportErrored' = transportErrored,
  }

  action submit_execute(fbConflict: bool): bool = all {
    state == Idle,
    fallbackOnConflict' = fbConflict,
    warmCount' = 0,
    if (hasCancelTombstone) all {
      state' = Finished,
      finishedStatus' = "cancelled",
      cancelRequested' = true,
      semUsed' = 0,
      seqList' = seqList.append(nextSeq),
      nextSeq' = nextSeq + 1,
    } else all {
      state' = Active,
      finishedStatus' = "",
      cancelRequested' = false,
      semUsed' = if (GROUPS.size() < GLOBAL_SEM_CAP) GROUPS.size() else GLOBAL_SEM_CAP,
      seqList' = seqList,
      nextSeq' = nextSeq,
    },
    hasCancelTombstone' = hasCancelTombstone,
    circuitOpen' = circuitOpen,
    circuitEmittedCount' = circuitEmittedCount,
    lastReadSeq' = lastReadSeq,
    acked' = acked,
    groups' = groups,
    transportErrored' = transportErrored,
  }

  action fire_wave(g: str, outcome: Outcome): bool = {
    val gs = groups.get(g)
    val candKey = if (g == "g1") (if (gs.candIdx == 0) "g1c0" else "g1c1")
                  else (if (gs.candIdx == 0) "g2c0" else "g2c1")
    val nextCircuit = circuitOpen or outcome == AuthExpired or outcome == RateLimited
    val emitCircuit = (not(circuitOpen)) and (outcome == AuthExpired or outcome == RateLimited)
    val updatedGroup =
      if (outcome == Filled)
        { ...gs, filled: true, stopped: true, wave: gs.wave + 1 }
      else if (outcome == NotOpenYet)
        if (gs.wave + 1 >= MAX_WAVES)
          { ...gs, stopped: true, wave: gs.wave + 1 }
        else
          { ...gs, wave: gs.wave + 1 }
      else if (outcome == Full or (outcome == Conflict and fallbackOnConflict))
        if (gs.candIdx + 1 < MAX_CANDS)
          { ...gs, candIdx: gs.candIdx + 1, wave: 0 }
        else
          { ...gs, stopped: true, wave: gs.wave + 1 }
      else
        { ...gs, stopped: true, wave: gs.wave + 1 }
    all {
      state == Active,
      not(circuitOpen),
      not(cancelRequested),
      not(gs.stopped),
      not(gs.filled),
      not(transportErrored.contains(candKey)),
      gs.wave < MAX_WAVES,
      gs.candIdx < MAX_CANDS,
      groups' = groups.set(g, updatedGroup),
      circuitOpen' = nextCircuit,
      circuitEmittedCount' = if (emitCircuit) circuitEmittedCount + 1 else circuitEmittedCount,
      transportErrored' = if (outcome == TransportError) transportErrored.union(Set(candKey)) else transportErrored,
      seqList' = seqList.append(nextSeq),
      nextSeq' = nextSeq + 1,
      state' = state,
      warmCount' = warmCount,
      hasCancelTombstone' = hasCancelTombstone,
      cancelRequested' = cancelRequested,
      fallbackOnConflict' = fallbackOnConflict,
      semUsed' = semUsed,
      lastReadSeq' = lastReadSeq,
      acked' = acked,
      finishedStatus' = finishedStatus,
    }
  }

  action complete_job = {
    val allDone = GROUPS.forall(g => groups.get(g).stopped)
    val filledCount = GROUPS.filter(g => groups.get(g).filled).size()
    val status =
      if (filledCount == GROUPS.size()) "succeeded"
      else if (filledCount > 0) "partial"
      else if (cancelRequested) "cancelled"
      else "failed"
    all {
      state == Active,
      allDone or circuitOpen or cancelRequested,
      state' = Finished,
      finishedStatus' = status,
      semUsed' = 0,
      seqList' = seqList.append(nextSeq),
      nextSeq' = nextSeq + 1,
      warmCount' = warmCount,
      hasCancelTombstone' = hasCancelTombstone,
      cancelRequested' = cancelRequested,
      fallbackOnConflict' = fallbackOnConflict,
      circuitOpen' = circuitOpen,
      circuitEmittedCount' = circuitEmittedCount,
      lastReadSeq' = lastReadSeq,
      acked' = acked,
      groups' = groups,
      transportErrored' = transportErrored,
    }
  }

  // Cursor-based lossless SSE delivery (advances lastReadSeq strictly by +1)
  action stream_next_event = all {
    state == Active or state == Finished,
    lastReadSeq < seqList.length(),
    lastReadSeq' = lastReadSeq + 1,
    state' = state,
    warmCount' = warmCount,
    hasCancelTombstone' = hasCancelTombstone,
    cancelRequested' = cancelRequested,
    fallbackOnConflict' = fallbackOnConflict,
    circuitOpen' = circuitOpen,
    circuitEmittedCount' = circuitEmittedCount,
    semUsed' = semUsed,
    seqList' = seqList,
    nextSeq' = nextSeq,
    acked' = acked,
    finishedStatus' = finishedStatus,
    groups' = groups,
    transportErrored' = transportErrored,
  }

  action ack_job = all {
    state == Finished,
    lastReadSeq == seqList.length(),
    not(acked),
    acked' = true,
    state' = Evicted,
    warmCount' = warmCount,
    hasCancelTombstone' = hasCancelTombstone,
    cancelRequested' = cancelRequested,
    fallbackOnConflict' = fallbackOnConflict,
    circuitOpen' = circuitOpen,
    circuitEmittedCount' = circuitEmittedCount,
    semUsed' = semUsed,
    seqList' = seqList,
    nextSeq' = nextSeq,
    lastReadSeq' = lastReadSeq,
    finishedStatus' = finishedStatus,
    groups' = groups,
    transportErrored' = transportErrored,
  }

  action step = any {
    warm_conn,
    expire_warm,
    cancel_job,
    submit_execute(false),
    submit_execute(true),
    nondet g = GROUPS.oneOf()
    any {
      fire_wave(g, Filled),
      fire_wave(g, NotOpenYet),
      fire_wave(g, Full),
      fire_wave(g, Conflict),
      fire_wave(g, AuthExpired),
      fire_wave(g, RateLimited),
      fire_wave(g, Duplicate),
      fire_wave(g, Busy),
      fire_wave(g, TransportError),
    },
    complete_job,
    stream_next_event,
    ack_job,
  }

  // ---------- Safety Invariants ----------

  val inv_circuit_tripped_at_most_once: bool = circuitEmittedCount <= 1

  val inv_semaphore_bound: bool = semUsed >= 0 and semUsed <= GLOBAL_SEM_CAP

  val inv_warm_bound: bool = warmCount >= 0 and warmCount <= WARM_CAP

  val inv_seq_strictly_monotonic_lossless: bool =
    seqList.length() == nextSeq - 1 and lastReadSeq <= seqList.length()

  val inv_status_matches_fills: bool = {
    val filledCount = GROUPS.filter(g => groups.get(g).filled).size()
    (state == Finished or state == Evicted) implies (
      if (filledCount == GROUPS.size()) finishedStatus == "succeeded"
      else if (filledCount > 0) finishedStatus == "partial"
      else if (cancelRequested) finishedStatus == "cancelled"
      else finishedStatus == "failed"
    )
  }

  val inv_evicted_after_ack: bool = (state == Evicted) implies acked

  val inv_all_safety: bool = all {
    inv_circuit_tripped_at_most_once,
    inv_semaphore_bound,
    inv_warm_bound,
    inv_seq_strictly_monotonic_lossless,
    inv_status_matches_fills,
    inv_evicted_after_ack,
  }

  // ---------- Unit Tests ----------
  run cancelTombstoneWinsTest = {
    init
      .then(cancel_job)
      .then(submit_execute(false))
      .then(stream_next_event)
      .then(ack_job)
      .expect(all {
        state == Evicted,
        finishedStatus == "cancelled",
        inv_all_safety,
      })
  }

  run fallbackOnFullAndPartialOnCircuitTest = {
    init
      .then(warm_conn)
      .then(submit_execute(false))
      .then(fire_wave("g1", Full))
      .then(fire_wave("g1", Filled))
      .then(fire_wave("g2", AuthExpired))
      .then(complete_job)
      .expect(all {
        state == Finished,
        finishedStatus == "partial",
        circuitEmittedCount == 1,
        inv_all_safety,
      })
  }

  run conflictStopsWithoutOptInTest = {
    init
      .then(submit_execute(false))
      .then(fire_wave("g1", Conflict))
      .expect(all {
        groups.get("g1").stopped,
        groups.get("g1").candIdx == 0,
        inv_all_safety,
      })
  }

  run conflictFallsBackWithOptInTest = {
    init
      .then(submit_execute(true))
      .then(fire_wave("g1", Conflict))
      .then(fire_wave("g1", Filled))
      .expect(all {
        groups.get("g1").filled,
        groups.get("g1").candIdx == 1,
        inv_all_safety,
      })
  }
}
