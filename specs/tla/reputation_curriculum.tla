------------------------- MODULE reputation_curriculum -------------------------

EXTENDS Integers, Sequences, FiniteSets, TLC, Apalache, Variants

VARIABLE
  (*
    @type: Bool;
  *)
  manualEdited

VARIABLE
  (*
    @type: Bool;
  *)
  manualOverwriteViolation

VARIABLE
  (*
    @type: Str;
  *)
  previewTokenState

VARIABLE
  (*
    @type: Bool;
  *)
  staleTokenApplied

VARIABLE
  (*
    @type: Bool;
  *)
  hiddenLeakOccurred

VARIABLE
  (*
    @type: Bool;
  *)
  mongoUp

VARIABLE
  (*
    @type: Int;
  *)
  auditCount

VARIABLE
  (*
    @type: Bool;
  *)
  tplCached

VARIABLE
  (*
    @type: Bool;
  *)
  tplFresh

VARIABLE
  (*
    @type: Bool;
  *)
  progCached

VARIABLE
  (*
    @type: Bool;
  *)
  progFresh

VARIABLE
  (*
    @type: Bool;
  *)
  cooldownActive

VARIABLE
  (*
    @type: Int;
  *)
  jwxtFetchCount

VARIABLE
  (*
    @type: Int;
  *)
  lastSnapHash

VARIABLE
  (*
    @type: Int;
  *)
  snapshotCount

VARIABLE
  (*
    @type: Bool;
  *)
  cooldownBypassViolation

VARIABLE
  (*
    @type: Str;
  *)
  entryStatus

VARIABLE
  (*
    @type: Bool;
  *)
  cacheMissViolation

VARIABLE
  (*
    @type: Bool;
  *)
  dupSnapshotViolation

VARIABLE
  (*
    @type: Bool;
  *)
  encryptedAtRest

VARIABLE
  (*
    @type: Bool;
  *)
  plaintextLeaked

(*
  @type: (() => Bool);
*)
init ==
  mongoUp = TRUE
    /\ entryStatus = "active"
    /\ encryptedAtRest = TRUE
    /\ plaintextLeaked = FALSE
    /\ manualEdited = FALSE
    /\ manualOverwriteViolation = FALSE
    /\ previewTokenState = "none"
    /\ staleTokenApplied = FALSE
    /\ hiddenLeakOccurred = FALSE
    /\ auditCount = 0
    /\ tplCached = FALSE
    /\ tplFresh = FALSE
    /\ progCached = FALSE
    /\ progFresh = FALSE
    /\ cooldownActive = FALSE
    /\ jwxtFetchCount = 0
    /\ lastSnapHash = 0
    /\ snapshotCount = 0
    /\ cooldownBypassViolation = FALSE
    /\ cacheMissViolation = FALSE
    /\ dupSnapshotViolation = FALSE

(*
  @type: ((Bool) => Bool);
*)
toggle_mongo(up_178) ==
  mongoUp /= up_178
    /\ mongoUp' := up_178
    /\ entryStatus' := entryStatus
    /\ encryptedAtRest' := encryptedAtRest
    /\ plaintextLeaked' := plaintextLeaked
    /\ manualEdited' := manualEdited
    /\ manualOverwriteViolation' := manualOverwriteViolation
    /\ previewTokenState' := previewTokenState
    /\ staleTokenApplied' := staleTokenApplied
    /\ hiddenLeakOccurred' := hiddenLeakOccurred
    /\ auditCount' := auditCount
    /\ tplCached' := tplCached
    /\ tplFresh' := tplFresh
    /\ progCached' := progCached
    /\ progFresh' := progFresh
    /\ cooldownActive' := cooldownActive
    /\ jwxtFetchCount' := jwxtFetchCount
    /\ lastSnapHash' := lastSnapHash
    /\ snapshotCount' := snapshotCount
    /\ cooldownBypassViolation' := cooldownBypassViolation
    /\ cacheMissViolation' := cacheMissViolation
    /\ dupSnapshotViolation' := dupSnapshotViolation

(*
  @type: (() => Bool);
*)
admin_manual_edit ==
  mongoUp
    /\ entryStatus /= "deleted"
    /\ auditCount < 5
    /\ manualEdited' := TRUE
    /\ encryptedAtRest' := TRUE
    /\ auditCount' := auditCount + 1
    /\ mongoUp' := mongoUp
    /\ entryStatus' := entryStatus
    /\ plaintextLeaked' := plaintextLeaked
    /\ manualOverwriteViolation' := manualOverwriteViolation
    /\ previewTokenState' := previewTokenState
    /\ staleTokenApplied' := staleTokenApplied
    /\ hiddenLeakOccurred' := hiddenLeakOccurred
    /\ tplCached' := tplCached
    /\ tplFresh' := tplFresh
    /\ progCached' := progCached
    /\ progFresh' := progFresh
    /\ cooldownActive' := cooldownActive
    /\ jwxtFetchCount' := jwxtFetchCount
    /\ lastSnapHash' := lastSnapHash
    /\ snapshotCount' := snapshotCount
    /\ cooldownBypassViolation' := cooldownBypassViolation
    /\ cacheMissViolation' := cacheMissViolation
    /\ dupSnapshotViolation' := dupSnapshotViolation

(*
  @type: ((Str) => Bool);
*)
admin_set_status(st_341) ==
  ((st_341 = "active" \/ st_341 = "hidden") \/ st_341 = "deleted")
    /\ mongoUp
    /\ entryStatus /= st_341
    /\ auditCount < 5
    /\ entryStatus' := st_341
    /\ auditCount' := auditCount + 1
    /\ mongoUp' := mongoUp
    /\ encryptedAtRest' := encryptedAtRest
    /\ plaintextLeaked' := plaintextLeaked
    /\ manualEdited' := manualEdited
    /\ manualOverwriteViolation' := manualOverwriteViolation
    /\ previewTokenState' := previewTokenState
    /\ staleTokenApplied' := staleTokenApplied
    /\ hiddenLeakOccurred' := hiddenLeakOccurred
    /\ tplCached' := tplCached
    /\ tplFresh' := tplFresh
    /\ progCached' := progCached
    /\ progFresh' := progFresh
    /\ cooldownActive' := cooldownActive
    /\ jwxtFetchCount' := jwxtFetchCount
    /\ lastSnapHash' := lastSnapHash
    /\ snapshotCount' := snapshotCount
    /\ cooldownBypassViolation' := cooldownBypassViolation
    /\ cacheMissViolation' := cacheMissViolation
    /\ dupSnapshotViolation' := dupSnapshotViolation

(*
  @type: (() => Bool);
*)
preview_excel ==
  mongoUp
    /\ previewTokenState' := "valid"
    /\ mongoUp' := mongoUp
    /\ entryStatus' := entryStatus
    /\ encryptedAtRest' := encryptedAtRest
    /\ plaintextLeaked' := plaintextLeaked
    /\ manualEdited' := manualEdited
    /\ manualOverwriteViolation' := manualOverwriteViolation
    /\ staleTokenApplied' := staleTokenApplied
    /\ hiddenLeakOccurred' := hiddenLeakOccurred
    /\ auditCount' := auditCount
    /\ tplCached' := tplCached
    /\ tplFresh' := tplFresh
    /\ progCached' := progCached
    /\ progFresh' := progFresh
    /\ cooldownActive' := cooldownActive
    /\ jwxtFetchCount' := jwxtFetchCount
    /\ lastSnapHash' := lastSnapHash
    /\ snapshotCount' := snapshotCount
    /\ cooldownBypassViolation' := cooldownBypassViolation
    /\ cacheMissViolation' := cacheMissViolation
    /\ dupSnapshotViolation' := dupSnapshotViolation

(*
  @type: (() => Bool);
*)
expire_preview_token ==
  previewTokenState = "valid"
    /\ previewTokenState' := "expired"
    /\ mongoUp' := mongoUp
    /\ entryStatus' := entryStatus
    /\ encryptedAtRest' := encryptedAtRest
    /\ plaintextLeaked' := plaintextLeaked
    /\ manualEdited' := manualEdited
    /\ manualOverwriteViolation' := manualOverwriteViolation
    /\ staleTokenApplied' := staleTokenApplied
    /\ hiddenLeakOccurred' := hiddenLeakOccurred
    /\ auditCount' := auditCount
    /\ tplCached' := tplCached
    /\ tplFresh' := tplFresh
    /\ progCached' := progCached
    /\ progFresh' := progFresh
    /\ cooldownActive' := cooldownActive
    /\ jwxtFetchCount' := jwxtFetchCount
    /\ lastSnapHash' := lastSnapHash
    /\ snapshotCount' := snapshotCount
    /\ cooldownBypassViolation' := cooldownBypassViolation
    /\ cacheMissViolation' := cacheMissViolation
    /\ dupSnapshotViolation' := dupSnapshotViolation

(*
  @type: ((Bool) => Bool);
*)
apply_import(overwriteManual_556) ==
  mongoUp
    /\ previewTokenState = "valid"
    /\ auditCount < 5
    /\ previewTokenState' := "used"
    /\ encryptedAtRest' := TRUE
    /\ auditCount' := auditCount + 1
    /\ manualEdited' := (IF overwriteManual_556 THEN FALSE ELSE manualEdited)
    /\ manualOverwriteViolation' := manualOverwriteViolation
    /\ mongoUp' := mongoUp
    /\ entryStatus' := entryStatus
    /\ plaintextLeaked' := plaintextLeaked
    /\ staleTokenApplied' := staleTokenApplied
    /\ hiddenLeakOccurred' := hiddenLeakOccurred
    /\ tplCached' := tplCached
    /\ tplFresh' := tplFresh
    /\ progCached' := progCached
    /\ progFresh' := progFresh
    /\ cooldownActive' := cooldownActive
    /\ jwxtFetchCount' := jwxtFetchCount
    /\ lastSnapHash' := lastSnapHash
    /\ snapshotCount' := snapshotCount
    /\ cooldownBypassViolation' := cooldownBypassViolation
    /\ cacheMissViolation' := cacheMissViolation
    /\ dupSnapshotViolation' := dupSnapshotViolation

(*
  @type: (() => Bool);
*)
student_read_public_detail ==
  hiddenLeakOccurred' := hiddenLeakOccurred
    /\ mongoUp' := mongoUp
    /\ entryStatus' := entryStatus
    /\ encryptedAtRest' := encryptedAtRest
    /\ plaintextLeaked' := plaintextLeaked
    /\ manualEdited' := manualEdited
    /\ manualOverwriteViolation' := manualOverwriteViolation
    /\ previewTokenState' := previewTokenState
    /\ staleTokenApplied' := staleTokenApplied
    /\ auditCount' := auditCount
    /\ tplCached' := tplCached
    /\ tplFresh' := tplFresh
    /\ progCached' := progCached
    /\ progFresh' := progFresh
    /\ cooldownActive' := cooldownActive
    /\ jwxtFetchCount' := jwxtFetchCount
    /\ lastSnapHash' := lastSnapHash
    /\ snapshotCount' := snapshotCount
    /\ cooldownBypassViolation' := cooldownBypassViolation
    /\ cacheMissViolation' := cacheMissViolation
    /\ dupSnapshotViolation' := dupSnapshotViolation

(*
  @type: (() => Bool);
*)
plan_read_cached ==
  mongoUp
    /\ (((tplCached /\ tplFresh) /\ progCached) /\ progFresh)
    /\ jwxtFetchCount' := jwxtFetchCount
    /\ mongoUp' := mongoUp
    /\ entryStatus' := entryStatus
    /\ encryptedAtRest' := encryptedAtRest
    /\ plaintextLeaked' := plaintextLeaked
    /\ manualEdited' := manualEdited
    /\ manualOverwriteViolation' := manualOverwriteViolation
    /\ previewTokenState' := previewTokenState
    /\ staleTokenApplied' := staleTokenApplied
    /\ hiddenLeakOccurred' := hiddenLeakOccurred
    /\ auditCount' := auditCount
    /\ tplCached' := tplCached
    /\ tplFresh' := tplFresh
    /\ progCached' := progCached
    /\ progFresh' := progFresh
    /\ cooldownActive' := cooldownActive
    /\ lastSnapHash' := lastSnapHash
    /\ snapshotCount' := snapshotCount
    /\ cooldownBypassViolation' := cooldownBypassViolation
    /\ cacheMissViolation' := cacheMissViolation
    /\ dupSnapshotViolation' := dupSnapshotViolation

(*
  @type: ((Int) => Bool);
*)
plan_force_refresh(newHash_785) ==
  mongoUp
    /\ ~cooldownActive
    /\ (newHash_785 = 1 \/ newHash_785 = 2)
    /\ jwxtFetchCount < 4
    /\ tplCached' := TRUE
    /\ tplFresh' := TRUE
    /\ progCached' := TRUE
    /\ progFresh' := TRUE
    /\ cooldownActive' := TRUE
    /\ jwxtFetchCount' := jwxtFetchCount + 1
    /\ snapshotCount'
      := (IF newHash_785 /= lastSnapHash
      THEN snapshotCount + 1
      ELSE snapshotCount)
    /\ lastSnapHash' := newHash_785
    /\ mongoUp' := mongoUp
    /\ entryStatus' := entryStatus
    /\ encryptedAtRest' := encryptedAtRest
    /\ plaintextLeaked' := plaintextLeaked
    /\ manualEdited' := manualEdited
    /\ manualOverwriteViolation' := manualOverwriteViolation
    /\ previewTokenState' := previewTokenState
    /\ staleTokenApplied' := staleTokenApplied
    /\ hiddenLeakOccurred' := hiddenLeakOccurred
    /\ auditCount' := auditCount
    /\ cooldownBypassViolation' := cooldownBypassViolation
    /\ cacheMissViolation' := cacheMissViolation
    /\ dupSnapshotViolation' := dupSnapshotViolation

(*
  @type: (() => Bool);
*)
cooldown_expire ==
  cooldownActive
    /\ cooldownActive' := FALSE
    /\ mongoUp' := mongoUp
    /\ entryStatus' := entryStatus
    /\ encryptedAtRest' := encryptedAtRest
    /\ plaintextLeaked' := plaintextLeaked
    /\ manualEdited' := manualEdited
    /\ manualOverwriteViolation' := manualOverwriteViolation
    /\ previewTokenState' := previewTokenState
    /\ staleTokenApplied' := staleTokenApplied
    /\ hiddenLeakOccurred' := hiddenLeakOccurred
    /\ auditCount' := auditCount
    /\ tplCached' := tplCached
    /\ tplFresh' := tplFresh
    /\ progCached' := progCached
    /\ progFresh' := progFresh
    /\ jwxtFetchCount' := jwxtFetchCount
    /\ lastSnapHash' := lastSnapHash
    /\ snapshotCount' := snapshotCount
    /\ cooldownBypassViolation' := cooldownBypassViolation
    /\ cacheMissViolation' := cacheMissViolation
    /\ dupSnapshotViolation' := dupSnapshotViolation

(*
  @type: (() => Bool);
*)
inv_all_safety ==
  encryptedAtRest
    /\ ~plaintextLeaked
    /\ ~manualOverwriteViolation
    /\ ~staleTokenApplied
    /\ ~hiddenLeakOccurred
    /\ ~cooldownBypassViolation
    /\ ~cacheMissViolation
    /\ ~dupSnapshotViolation
    /\ snapshotCount <= jwxtFetchCount

(*
  @type: (() => Bool);
*)
step ==
  toggle_mongo(FALSE)
    \/ toggle_mongo(TRUE)
    \/ admin_manual_edit
    \/ admin_set_status("hidden")
    \/ admin_set_status("active")
    \/ admin_set_status("deleted")
    \/ preview_excel
    \/ expire_preview_token
    \/ apply_import(FALSE)
    \/ apply_import(TRUE)
    \/ student_read_public_detail
    \/ plan_read_cached
    \/ plan_force_refresh(1)
    \/ plan_force_refresh(2)
    \/ cooldown_expire

(*
  @type: (() => Bool);
*)
q_init == init

(*
  @type: (() => Bool);
*)
q_step == step

================================================================================
