---- MODULE backend_races_fair ----
EXTENDS backend_races

vars == <<
  userDisabled, accountVersion, sessionActive, zombieHeartbeatAllowed,
  preflightRunning, filledGroups, jobStatus, engineRun, engineFinished,
  scopedTombstoneR1, r2CancelledByR1, r2BlockedByFinishedR1, outboxHealthy,
  outboxHealthyAttempts, outboxHealthyLease, outboxPoison, outboxPoisonAttempts,
  mongoObsCount, mongoDossierTs, globalFireAt, globalCatalogTs,
  concurrentScheduleUpdated, recoveredNoBatch, recoveredReconciled
>>

StateConstraint ==
  accountVersion <= 3
    /\ outboxHealthyAttempts <= 2
    /\ outboxPoisonAttempts <= 2

FairSpec ==
  q_init
    /\ [][q_step]_vars
    /\ WF_vars(outbox_drop_poison)
    /\ SF_vars(outbox_claim_healthy)
    /\ SF_vars(outbox_complete_healthy)
    /\ WF_vars(reconcile_via_timetable_fallback)

live_healthy_outbox_delivered_despite_poison ==
  <>(outboxHealthy = OBDone /\ mongoObsCount = 1)

live_recovery_eventually_confirms ==
  [](recoveredNoBatch => <>recoveredReconciled)
====
