---- MODULE executor_ipc_fair ----
EXTENDS executor_ipc

vars == <<
  state, warmCount, hasCancelTombstone, cancelRequested, fallbackOnConflict,
  circuitOpen, circuitEmittedCount, semUsed, seqList, nextSeq, lastReadSeq,
  acked, finishedStatus, groups, transportErrored
>>

FairSpec ==
  q_init
    /\ [][q_step]_vars
    /\ WF_vars(complete_job)
    /\ WF_vars(stream_next_event)
    /\ WF_vars(ack_job)

live_finished_eventually_acked ==
  []((state = Finished) => <>(state = Evicted /\ acked))

live_events_drained_or_acked ==
  []((lastReadSeq < Len(seqList) /\ state # Evicted) => <>(lastReadSeq = Len(seqList) \/ acked))
====
