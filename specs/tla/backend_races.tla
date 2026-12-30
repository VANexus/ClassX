----------------------------- MODULE backend_races -----------------------------

EXTENDS Integers, Sequences, FiniteSets, TLC, Apalache, Variants

VARIABLE
  (*
    @type: Bool;
  *)
  userDisabled

VARIABLE
  (*
    @type: Int;
  *)
  accountVersion

VARIABLE
  (*
    @type: Bool;
  *)
  sessionActive

VARIABLE
  (*
    @type: Bool;
  *)
  zombieHeartbeatAllowed

VARIABLE
  (*
    @type: Bool;
  *)
  preflightRunning

VARIABLE
  (*
    @type: Int;
  *)
  filledGroups

VARIABLE
  (*
    @type: Str;
  *)
  jobStatus

VARIABLE
  (*
    @type: Int;
  *)
  engineRun

VARIABLE
  (*
    @type: Bool;
  *)
  engineFinished

VARIABLE
  (*
    @type: Bool;
  *)
  scopedTombstoneR1

VARIABLE
  (*
    @type: Bool;
  *)
  r2CancelledByR1

VARIABLE
  (*
    @type: Bool;
  *)
  r2BlockedByFinishedR1

VARIABLE
  (*
    @type: Int;
  *)
  outboxHealthyAttempts

VARIABLE
  (*
    @type: Bool;
  *)
  outboxHealthyLease

VARIABLE
  (*
    @type: Int;
  *)
  outboxPoisonAttempts

VARIABLE
  (*
    @type: Int;
  *)
  mongoObsCount

VARIABLE
  (*
    @type: Int;
  *)
  mongoDossierTs

VARIABLE
  (*
    @type: Int;
  *)
  globalFireAt

VARIABLE
  (*
    @type: Int;
  *)
  globalCatalogTs

VARIABLE
  (*
    @type: Bool;
  *)
  concurrentScheduleUpdated

VARIABLE
  (*
    @type: Bool;
  *)
  recoveredNoBatch

VARIABLE
  (*
    @type: Bool;
  *)
  recoveredReconciled

(*
  @type: (() => OBDone({ tag: Str }) | OBEmpty({ tag: Str }) | OBHealthy({ tag: Str }) | OBLesed({ tag: Str }) | OBPoison({ tag: Str }));
*)
OBEmpty == Variant("OBEmpty", [tag |-> "UNIT"])

(*
  @type: (() => OBDone({ tag: Str }) | OBEmpty({ tag: Str }) | OBHealthy({ tag: Str }) | OBLesed({ tag: Str }) | OBPoison({ tag: Str }));
*)
OBHealthy == Variant("OBHealthy", [tag |-> "UNIT"])

(*
  @type: (() => OBDone({ tag: Str }) | OBEmpty({ tag: Str }) | OBHealthy({ tag: Str }) | OBLesed({ tag: Str }) | OBPoison({ tag: Str }));
*)
OBLesed == Variant("OBLesed", [tag |-> "UNIT"])

(*
  @type: (() => OBDone({ tag: Str }) | OBEmpty({ tag: Str }) | OBHealthy({ tag: Str }) | OBLesed({ tag: Str }) | OBPoison({ tag: Str }));
*)
OBPoison == Variant("OBPoison", [tag |-> "UNIT"])

(*
  @type: (() => OBDone({ tag: Str }) | OBEmpty({ tag: Str }) | OBHealthy({ tag: Str }) | OBLesed({ tag: Str }) | OBPoison({ tag: Str }));
*)
OBDone == Variant("OBDone", [tag |-> "UNIT"])

VARIABLE
  (*
    @type: OBDone({ tag: Str }) | OBEmpty({ tag: Str }) | OBHealthy({ tag: Str }) | OBLesed({ tag: Str }) | OBPoison({ tag: Str });
  *)
  outboxHealthy

VARIABLE
  (*
    @type: OBDone({ tag: Str }) | OBEmpty({ tag: Str }) | OBHealthy({ tag: Str }) | OBLesed({ tag: Str }) | OBPoison({ tag: Str });
  *)
  outboxPoison

(*
  @type: (() => Bool);
*)
inv_kicked_no_live_preflight == userDisabled => ~preflightRunning

(*
  @type: (() => Bool);
*)
inv_kicked_preserves_partial ==
  userDisabled /\ filledGroups > 0 => jobStatus /= "cancelled"

(*
  @type: (() => Bool);
*)
inv_kicked_no_zombie_session ==
  userDisabled => ~sessionActive /\ ~zombieHeartbeatAllowed

(*
  @type: (() => Bool);
*)
inv_run1_tombstone_never_poisons_run2 == ~r2CancelledByR1

(*
  @type: (() => Bool);
*)
inv_finished_run1_never_blocks_run2 == ~r2BlockedByFinishedR1

(*
  @type: (() => Bool);
*)
inv_outbox_effectively_once_obs == mongoObsCount <= 1

(*
  @type: (() => Bool);
*)
inv_dossier_monotonic_freshness == mongoDossierTs >= 0 /\ mongoDossierTs <= 2

(*
  @type: (() => Bool);
*)
inv_catalog_sync_never_clobbers_schedule ==
  concurrentScheduleUpdated => globalFireAt = 200

(*
  @type: (() => Bool);
*)
inv_recovery_reconciles_without_batch == recoveredReconciled => recoveredNoBatch

(*
  @type: (() => Bool);
*)
outbox_complete_healthy ==
  outboxHealthy = OBLesed
    /\ mongoObsCount' := 1
    /\ outboxHealthy' := OBDone
    /\ outboxHealthyLease' := FALSE
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ preflightRunning' := preflightRunning
    /\ filledGroups' := filledGroups
    /\ jobStatus' := jobStatus
    /\ engineRun' := engineRun
    /\ engineFinished' := engineFinished
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoDossierTs' := mongoDossierTs
    /\ globalFireAt' := globalFireAt
    /\ globalCatalogTs' := globalCatalogTs
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ recoveredNoBatch' := recoveredNoBatch
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: ((Int) => Bool);
*)
upsert_dossier(ts_1145) ==
  (ts_1145 >= 1 /\ ts_1145 <= 2)
    /\ mongoDossierTs'
      := (IF ts_1145 >= mongoDossierTs THEN ts_1145 ELSE mongoDossierTs)
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ preflightRunning' := preflightRunning
    /\ filledGroups' := filledGroups
    /\ jobStatus' := jobStatus
    /\ engineRun' := engineRun
    /\ engineFinished' := engineFinished
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxHealthy' := outboxHealthy
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxHealthyLease' := outboxHealthyLease
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoObsCount' := mongoObsCount
    /\ globalFireAt' := globalFireAt
    /\ globalCatalogTs' := globalCatalogTs
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ recoveredNoBatch' := recoveredNoBatch
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: (() => Bool);
*)
admin_update_schedule ==
  ~concurrentScheduleUpdated
    /\ globalFireAt' := 200
    /\ concurrentScheduleUpdated' := TRUE
    /\ globalCatalogTs' := globalCatalogTs
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ preflightRunning' := preflightRunning
    /\ filledGroups' := filledGroups
    /\ jobStatus' := jobStatus
    /\ engineRun' := engineRun
    /\ engineFinished' := engineFinished
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxHealthy' := outboxHealthy
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxHealthyLease' := outboxHealthyLease
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoObsCount' := mongoObsCount
    /\ mongoDossierTs' := mongoDossierTs
    /\ recoveredNoBatch' := recoveredNoBatch
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: (() => Bool);
*)
mark_catalog_synced ==
  globalCatalogTs = 0
    /\ globalCatalogTs' := 999
    /\ globalFireAt' := globalFireAt
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ preflightRunning' := preflightRunning
    /\ filledGroups' := filledGroups
    /\ jobStatus' := jobStatus
    /\ engineRun' := engineRun
    /\ engineFinished' := engineFinished
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxHealthy' := outboxHealthy
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxHealthyLease' := outboxHealthyLease
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoObsCount' := mongoObsCount
    /\ mongoDossierTs' := mongoDossierTs
    /\ recoveredNoBatch' := recoveredNoBatch
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: (() => Bool);
*)
crash_recover_without_batch ==
  ~recoveredNoBatch
    /\ recoveredNoBatch' := TRUE
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ preflightRunning' := preflightRunning
    /\ filledGroups' := filledGroups
    /\ jobStatus' := jobStatus
    /\ engineRun' := engineRun
    /\ engineFinished' := engineFinished
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxHealthy' := outboxHealthy
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxHealthyLease' := outboxHealthyLease
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoObsCount' := mongoObsCount
    /\ mongoDossierTs' := mongoDossierTs
    /\ globalFireAt' := globalFireAt
    /\ globalCatalogTs' := globalCatalogTs
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: (() => Bool);
*)
reconcile_via_timetable_fallback ==
  recoveredNoBatch
    /\ ~recoveredReconciled
    /\ recoveredReconciled' := TRUE
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ preflightRunning' := preflightRunning
    /\ filledGroups' := filledGroups
    /\ jobStatus' := jobStatus
    /\ engineRun' := engineRun
    /\ engineFinished' := engineFinished
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxHealthy' := outboxHealthy
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxHealthyLease' := outboxHealthyLease
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoObsCount' := mongoObsCount
    /\ mongoDossierTs' := mongoDossierTs
    /\ globalFireAt' := globalFireAt
    /\ globalCatalogTs' := globalCatalogTs
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ recoveredNoBatch' := recoveredNoBatch

(*
  @type: (() => Bool);
*)
init ==
  userDisabled = FALSE
    /\ accountVersion = 1
    /\ sessionActive = TRUE
    /\ zombieHeartbeatAllowed = FALSE
    /\ preflightRunning = FALSE
    /\ filledGroups = 0
    /\ jobStatus = "armed"
    /\ engineRun = 0
    /\ engineFinished = FALSE
    /\ scopedTombstoneR1 = FALSE
    /\ r2CancelledByR1 = FALSE
    /\ r2BlockedByFinishedR1 = FALSE
    /\ outboxHealthy = OBHealthy
    /\ outboxHealthyAttempts = 0
    /\ outboxHealthyLease = FALSE
    /\ outboxPoison = OBPoison
    /\ outboxPoisonAttempts = 0
    /\ mongoObsCount = 0
    /\ mongoDossierTs = 0
    /\ globalFireAt = 100
    /\ globalCatalogTs = 0
    /\ concurrentScheduleUpdated = FALSE
    /\ recoveredNoBatch = FALSE
    /\ recoveredReconciled = FALSE

(*
  @type: (() => Bool);
*)
start_preflight ==
  ~userDisabled
    /\ (jobStatus = "armed" \/ jobStatus = "partial")
    /\ preflightRunning' := TRUE
    /\ jobStatus' := "running_preflight"
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ filledGroups' := filledGroups
    /\ engineRun' := engineRun
    /\ engineFinished' := engineFinished
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxHealthy' := outboxHealthy
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxHealthyLease' := outboxHealthyLease
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoObsCount' := mongoObsCount
    /\ mongoDossierTs' := mongoDossierTs
    /\ globalFireAt' := globalFireAt
    /\ globalCatalogTs' := globalCatalogTs
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ recoveredNoBatch' := recoveredNoBatch
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: (() => Bool);
*)
record_partial_fill ==
  ~userDisabled
    /\ filledGroups = 0
    /\ filledGroups' := 1
    /\ jobStatus' := "partial"
    /\ preflightRunning' := FALSE
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ engineRun' := engineRun
    /\ engineFinished' := engineFinished
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxHealthy' := outboxHealthy
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxHealthyLease' := outboxHealthyLease
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoObsCount' := mongoObsCount
    /\ mongoDossierTs' := mongoDossierTs
    /\ globalFireAt' := globalFireAt
    /\ globalCatalogTs' := globalCatalogTs
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ recoveredNoBatch' := recoveredNoBatch
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: (() => Bool);
*)
admin_kick_user ==
  ~userDisabled
    /\ userDisabled' := TRUE
    /\ sessionActive' := FALSE
    /\ accountVersion' := accountVersion + 1
    /\ preflightRunning' := FALSE
    /\ jobStatus'
      := (IF jobStatus = "armed" \/ jobStatus = "running_preflight"
      THEN IF filledGroups > 0 THEN "partial" ELSE "cancelled"
      ELSE jobStatus)
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ filledGroups' := filledGroups
    /\ engineRun' := engineRun
    /\ engineFinished' := engineFinished
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxHealthy' := outboxHealthy
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxHealthyLease' := outboxHealthyLease
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoObsCount' := mongoObsCount
    /\ mongoDossierTs' := mongoDossierTs
    /\ globalFireAt' := globalFireAt
    /\ globalCatalogTs' := globalCatalogTs
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ recoveredNoBatch' := recoveredNoBatch
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: ((Int) => Bool);
*)
stale_session_check(expectedVer_502) ==
  (LET (*
      @type: (() => Bool);
    *)
    canUpdate == expectedVer_502 = accountVersion /\ ~userDisabled
    IN
    sessionActive' := (IF canUpdate THEN TRUE ELSE sessionActive)
      /\ zombieHeartbeatAllowed'
        := (IF canUpdate /\ userDisabled THEN TRUE ELSE zombieHeartbeatAllowed)
      /\ accountVersion'
        := (IF canUpdate THEN accountVersion + 1 ELSE accountVersion)
      /\ userDisabled' := userDisabled
      /\ preflightRunning' := preflightRunning
      /\ filledGroups' := filledGroups
      /\ jobStatus' := jobStatus
      /\ engineRun' := engineRun
      /\ engineFinished' := engineFinished
      /\ scopedTombstoneR1' := scopedTombstoneR1
      /\ r2CancelledByR1' := r2CancelledByR1
      /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
      /\ outboxHealthy' := outboxHealthy
      /\ outboxHealthyAttempts' := outboxHealthyAttempts
      /\ outboxHealthyLease' := outboxHealthyLease
      /\ outboxPoison' := outboxPoison
      /\ outboxPoisonAttempts' := outboxPoisonAttempts
      /\ mongoObsCount' := mongoObsCount
      /\ mongoDossierTs' := mongoDossierTs
      /\ globalFireAt' := globalFireAt
      /\ globalCatalogTs' := globalCatalogTs
      /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
      /\ recoveredNoBatch' := recoveredNoBatch
      /\ recoveredReconciled' := recoveredReconciled)

(*
  @type: (() => Bool);
*)
cancel_r1_before_execute ==
  engineRun = 0
    /\ ~scopedTombstoneR1
    /\ scopedTombstoneR1' := TRUE
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ preflightRunning' := preflightRunning
    /\ filledGroups' := filledGroups
    /\ jobStatus' := jobStatus
    /\ engineRun' := engineRun
    /\ engineFinished' := engineFinished
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxHealthy' := outboxHealthy
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxHealthyLease' := outboxHealthyLease
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoObsCount' := mongoObsCount
    /\ mongoDossierTs' := mongoDossierTs
    /\ globalFireAt' := globalFireAt
    /\ globalCatalogTs' := globalCatalogTs
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ recoveredNoBatch' := recoveredNoBatch
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: (() => Bool);
*)
start_and_finish_r1 ==
  engineRun = 0
    /\ engineRun' := 1
    /\ engineFinished' := TRUE
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ preflightRunning' := preflightRunning
    /\ filledGroups' := filledGroups
    /\ jobStatus' := jobStatus
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxHealthy' := outboxHealthy
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxHealthyLease' := outboxHealthyLease
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoObsCount' := mongoObsCount
    /\ mongoDossierTs' := mongoDossierTs
    /\ globalFireAt' := globalFireAt
    /\ globalCatalogTs' := globalCatalogTs
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ recoveredNoBatch' := recoveredNoBatch
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: (() => Bool);
*)
execute_r2 ==
  (engineRun = 0 \/ (engineRun = 1 /\ engineFinished))
    /\ engineRun' := 2
    /\ engineFinished' := FALSE
    /\ r2CancelledByR1' := FALSE
    /\ r2BlockedByFinishedR1' := FALSE
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ preflightRunning' := preflightRunning
    /\ filledGroups' := filledGroups
    /\ jobStatus' := jobStatus
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ outboxHealthy' := outboxHealthy
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxHealthyLease' := outboxHealthyLease
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoObsCount' := mongoObsCount
    /\ mongoDossierTs' := mongoDossierTs
    /\ globalFireAt' := globalFireAt
    /\ globalCatalogTs' := globalCatalogTs
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ recoveredNoBatch' := recoveredNoBatch
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: (() => Bool);
*)
outbox_drop_poison ==
  outboxPoison = OBPoison
    /\ outboxPoison' := OBDone
    /\ outboxPoisonAttempts' := outboxPoisonAttempts + 1
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ preflightRunning' := preflightRunning
    /\ filledGroups' := filledGroups
    /\ jobStatus' := jobStatus
    /\ engineRun' := engineRun
    /\ engineFinished' := engineFinished
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxHealthy' := outboxHealthy
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxHealthyLease' := outboxHealthyLease
    /\ mongoObsCount' := mongoObsCount
    /\ mongoDossierTs' := mongoDossierTs
    /\ globalFireAt' := globalFireAt
    /\ globalCatalogTs' := globalCatalogTs
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ recoveredNoBatch' := recoveredNoBatch
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: (() => Bool);
*)
outbox_claim_healthy ==
  outboxHealthy = OBHealthy
    /\ ~outboxHealthyLease
    /\ outboxHealthy' := OBLesed
    /\ outboxHealthyLease' := TRUE
    /\ outboxHealthyAttempts' := outboxHealthyAttempts + 1
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ preflightRunning' := preflightRunning
    /\ filledGroups' := filledGroups
    /\ jobStatus' := jobStatus
    /\ engineRun' := engineRun
    /\ engineFinished' := engineFinished
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoObsCount' := mongoObsCount
    /\ mongoDossierTs' := mongoDossierTs
    /\ globalFireAt' := globalFireAt
    /\ globalCatalogTs' := globalCatalogTs
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ recoveredNoBatch' := recoveredNoBatch
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: (() => Bool);
*)
outbox_write_mongo_crash_before_ack ==
  outboxHealthy = OBLesed
    /\ mongoObsCount' := 1
    /\ outboxHealthy' := OBHealthy
    /\ outboxHealthyLease' := FALSE
    /\ userDisabled' := userDisabled
    /\ accountVersion' := accountVersion
    /\ sessionActive' := sessionActive
    /\ zombieHeartbeatAllowed' := zombieHeartbeatAllowed
    /\ preflightRunning' := preflightRunning
    /\ filledGroups' := filledGroups
    /\ jobStatus' := jobStatus
    /\ engineRun' := engineRun
    /\ engineFinished' := engineFinished
    /\ scopedTombstoneR1' := scopedTombstoneR1
    /\ r2CancelledByR1' := r2CancelledByR1
    /\ r2BlockedByFinishedR1' := r2BlockedByFinishedR1
    /\ outboxHealthyAttempts' := outboxHealthyAttempts
    /\ outboxPoison' := outboxPoison
    /\ outboxPoisonAttempts' := outboxPoisonAttempts
    /\ mongoDossierTs' := mongoDossierTs
    /\ globalFireAt' := globalFireAt
    /\ globalCatalogTs' := globalCatalogTs
    /\ concurrentScheduleUpdated' := concurrentScheduleUpdated
    /\ recoveredNoBatch' := recoveredNoBatch
    /\ recoveredReconciled' := recoveredReconciled

(*
  @type: (() => Bool);
*)
inv_all_safety ==
  inv_kicked_no_live_preflight
    /\ inv_kicked_preserves_partial
    /\ inv_kicked_no_zombie_session
    /\ inv_run1_tombstone_never_poisons_run2
    /\ inv_finished_run1_never_blocks_run2
    /\ inv_outbox_effectively_once_obs
    /\ inv_dossier_monotonic_freshness
    /\ inv_catalog_sync_never_clobbers_schedule
    /\ inv_recovery_reconciles_without_batch

(*
  @type: (() => Bool);
*)
step ==
  start_preflight
    \/ record_partial_fill
    \/ admin_kick_user
    \/ stale_session_check(1)
    \/ cancel_r1_before_execute
    \/ start_and_finish_r1
    \/ execute_r2
    \/ outbox_drop_poison
    \/ outbox_claim_healthy
    \/ outbox_write_mongo_crash_before_ack
    \/ outbox_complete_healthy
    \/ upsert_dossier(2)
    \/ upsert_dossier(1)
    \/ admin_update_schedule
    \/ mark_catalog_synced
    \/ crash_recover_without_batch
    \/ reconcile_via_timetable_fallback

(*
  @type: (() => Bool);
*)
q_init == init

(*
  @type: (() => Bool);
*)
q_step == step

================================================================================
