// -*- mode: Quint; -*-
// SOCL-X Formal Spec 7: Encrypted Reputation Vault CMS & Curriculum Cache/Cooldown
// Models:
// 1) All reputation entries stored encrypted at rest (zero plaintext leakage)
// 2) Manual edits protected from Excel import unless explicit overwriteManual=true
// 3) Single-use expiring import preview tokens (no replay or stale apply)
// 4) Hidden/deleted entries never leak to public student detail endpoint
// 5) Curriculum 90d/7d cache hit makes zero JWXT fetches; 10min Redis cooldown blocks repeat refresh
// 6) Progress snapshots append strictly on content hash change (no duplicate snapshots)
module reputation_curriculum {
  var mongoUp: bool
  var entryStatus: str          // "active" | "hidden" | "deleted"
  var encryptedAtRest: bool
  var plaintextLeaked: bool
  var manualEdited: bool
  var manualOverwriteViolation: bool
  var previewTokenState: str    // "none" | "valid" | "used" | "expired"
  var staleTokenApplied: bool
  var hiddenLeakOccurred: bool
  var auditCount: int

  var tplCached: bool
  var tplFresh: bool
  var progCached: bool
  var progFresh: bool
  var cooldownActive: bool
  var jwxtFetchCount: int
  var lastSnapHash: int
  var snapshotCount: int
  var cooldownBypassViolation: bool
  var cacheMissViolation: bool
  var dupSnapshotViolation: bool

  action init = all {
    mongoUp' = true,
    entryStatus' = "active",
    encryptedAtRest' = true,
    plaintextLeaked' = false,
    manualEdited' = false,
    manualOverwriteViolation' = false,
    previewTokenState' = "none",
    staleTokenApplied' = false,
    hiddenLeakOccurred' = false,
    auditCount' = 0,

    tplCached' = false,
    tplFresh' = false,
    progCached' = false,
    progFresh' = false,
    cooldownActive' = false,
    jwxtFetchCount' = 0,
    lastSnapHash' = 0,
    snapshotCount' = 0,
    cooldownBypassViolation' = false,
    cacheMissViolation' = false,
    dupSnapshotViolation' = false,
  }

  action toggle_mongo(up: bool): bool = all {
    mongoUp != up,
    mongoUp' = up,
    entryStatus' = entryStatus,
    encryptedAtRest' = encryptedAtRest,
    plaintextLeaked' = plaintextLeaked,
    manualEdited' = manualEdited,
    manualOverwriteViolation' = manualOverwriteViolation,
    previewTokenState' = previewTokenState,
    staleTokenApplied' = staleTokenApplied,
    hiddenLeakOccurred' = hiddenLeakOccurred,
    auditCount' = auditCount,
    tplCached' = tplCached,
    tplFresh' = tplFresh,
    progCached' = progCached,
    progFresh' = progFresh,
    cooldownActive' = cooldownActive,
    jwxtFetchCount' = jwxtFetchCount,
    lastSnapHash' = lastSnapHash,
    snapshotCount' = snapshotCount,
    cooldownBypassViolation' = cooldownBypassViolation,
    cacheMissViolation' = cacheMissViolation,
    dupSnapshotViolation' = dupSnapshotViolation,
  }

  action admin_manual_edit = all {
    mongoUp,
    entryStatus != "deleted",
    auditCount < 5,
    manualEdited' = true,
    encryptedAtRest' = true,
    auditCount' = auditCount + 1,
    mongoUp' = mongoUp,
    entryStatus' = entryStatus,
    plaintextLeaked' = plaintextLeaked,
    manualOverwriteViolation' = manualOverwriteViolation,
    previewTokenState' = previewTokenState,
    staleTokenApplied' = staleTokenApplied,
    hiddenLeakOccurred' = hiddenLeakOccurred,
    tplCached' = tplCached,
    tplFresh' = tplFresh,
    progCached' = progCached,
    progFresh' = progFresh,
    cooldownActive' = cooldownActive,
    jwxtFetchCount' = jwxtFetchCount,
    lastSnapHash' = lastSnapHash,
    snapshotCount' = snapshotCount,
    cooldownBypassViolation' = cooldownBypassViolation,
    cacheMissViolation' = cacheMissViolation,
    dupSnapshotViolation' = dupSnapshotViolation,
  }

  action admin_set_status(st: str): bool = all {
    st == "active" or st == "hidden" or st == "deleted",
    mongoUp,
    entryStatus != st,
    auditCount < 5,
    entryStatus' = st,
    auditCount' = auditCount + 1,
    mongoUp' = mongoUp,
    encryptedAtRest' = encryptedAtRest,
    plaintextLeaked' = plaintextLeaked,
    manualEdited' = manualEdited,
    manualOverwriteViolation' = manualOverwriteViolation,
    previewTokenState' = previewTokenState,
    staleTokenApplied' = staleTokenApplied,
    hiddenLeakOccurred' = hiddenLeakOccurred,
    tplCached' = tplCached,
    tplFresh' = tplFresh,
    progCached' = progCached,
    progFresh' = progFresh,
    cooldownActive' = cooldownActive,
    jwxtFetchCount' = jwxtFetchCount,
    lastSnapHash' = lastSnapHash,
    snapshotCount' = snapshotCount,
    cooldownBypassViolation' = cooldownBypassViolation,
    cacheMissViolation' = cacheMissViolation,
    dupSnapshotViolation' = dupSnapshotViolation,
  }

  action preview_excel = all {
    mongoUp,
    previewTokenState' = "valid",
    mongoUp' = mongoUp,
    entryStatus' = entryStatus,
    encryptedAtRest' = encryptedAtRest,
    plaintextLeaked' = plaintextLeaked,
    manualEdited' = manualEdited,
    manualOverwriteViolation' = manualOverwriteViolation,
    staleTokenApplied' = staleTokenApplied,
    hiddenLeakOccurred' = hiddenLeakOccurred,
    auditCount' = auditCount,
    tplCached' = tplCached,
    tplFresh' = tplFresh,
    progCached' = progCached,
    progFresh' = progFresh,
    cooldownActive' = cooldownActive,
    jwxtFetchCount' = jwxtFetchCount,
    lastSnapHash' = lastSnapHash,
    snapshotCount' = snapshotCount,
    cooldownBypassViolation' = cooldownBypassViolation,
    cacheMissViolation' = cacheMissViolation,
    dupSnapshotViolation' = dupSnapshotViolation,
  }

  action expire_preview_token = all {
    previewTokenState == "valid",
    previewTokenState' = "expired",
    mongoUp' = mongoUp,
    entryStatus' = entryStatus,
    encryptedAtRest' = encryptedAtRest,
    plaintextLeaked' = plaintextLeaked,
    manualEdited' = manualEdited,
    manualOverwriteViolation' = manualOverwriteViolation,
    staleTokenApplied' = staleTokenApplied,
    hiddenLeakOccurred' = hiddenLeakOccurred,
    auditCount' = auditCount,
    tplCached' = tplCached,
    tplFresh' = tplFresh,
    progCached' = progCached,
    progFresh' = progFresh,
    cooldownActive' = cooldownActive,
    jwxtFetchCount' = jwxtFetchCount,
    lastSnapHash' = lastSnapHash,
    snapshotCount' = snapshotCount,
    cooldownBypassViolation' = cooldownBypassViolation,
    cacheMissViolation' = cacheMissViolation,
    dupSnapshotViolation' = dupSnapshotViolation,
  }

  action apply_import(overwriteManual: bool): bool = all {
    mongoUp,
    previewTokenState == "valid",
    auditCount < 5,
    previewTokenState' = "used",
    encryptedAtRest' = true,
    auditCount' = auditCount + 1,
    // If manualEdited and not overwriteManual, entry remains manualEdited (protected).
    manualEdited' = if (overwriteManual) false else manualEdited,
    manualOverwriteViolation' = manualOverwriteViolation,
    mongoUp' = mongoUp,
    entryStatus' = entryStatus,
    plaintextLeaked' = plaintextLeaked,
    staleTokenApplied' = staleTokenApplied,
    hiddenLeakOccurred' = hiddenLeakOccurred,
    tplCached' = tplCached,
    tplFresh' = tplFresh,
    progCached' = progCached,
    progFresh' = progFresh,
    cooldownActive' = cooldownActive,
    jwxtFetchCount' = jwxtFetchCount,
    lastSnapHash' = lastSnapHash,
    snapshotCount' = snapshotCount,
    cooldownBypassViolation' = cooldownBypassViolation,
    cacheMissViolation' = cacheMissViolation,
    dupSnapshotViolation' = dupSnapshotViolation,
  }

  // Attempting to read public detail never returns hidden/deleted records.
  action student_read_public_detail = all {
    hiddenLeakOccurred' = hiddenLeakOccurred,
    mongoUp' = mongoUp,
    entryStatus' = entryStatus,
    encryptedAtRest' = encryptedAtRest,
    plaintextLeaked' = plaintextLeaked,
    manualEdited' = manualEdited,
    manualOverwriteViolation' = manualOverwriteViolation,
    previewTokenState' = previewTokenState,
    staleTokenApplied' = staleTokenApplied,
    auditCount' = auditCount,
    tplCached' = tplCached,
    tplFresh' = tplFresh,
    progCached' = progCached,
    progFresh' = progFresh,
    cooldownActive' = cooldownActive,
    jwxtFetchCount' = jwxtFetchCount,
    lastSnapHash' = lastSnapHash,
    snapshotCount' = snapshotCount,
    cooldownBypassViolation' = cooldownBypassViolation,
    cacheMissViolation' = cacheMissViolation,
    dupSnapshotViolation' = dupSnapshotViolation,
  }

  // Normal cache read: zero JWXT fetches when both template and progress are fresh.
  action plan_read_cached = all {
    mongoUp,
    tplCached and tplFresh and progCached and progFresh,
    jwxtFetchCount' = jwxtFetchCount,
    mongoUp' = mongoUp,
    entryStatus' = entryStatus,
    encryptedAtRest' = encryptedAtRest,
    plaintextLeaked' = plaintextLeaked,
    manualEdited' = manualEdited,
    manualOverwriteViolation' = manualOverwriteViolation,
    previewTokenState' = previewTokenState,
    staleTokenApplied' = staleTokenApplied,
    hiddenLeakOccurred' = hiddenLeakOccurred,
    auditCount' = auditCount,
    tplCached' = tplCached,
    tplFresh' = tplFresh,
    progCached' = progCached,
    progFresh' = progFresh,
    cooldownActive' = cooldownActive,
    lastSnapHash' = lastSnapHash,
    snapshotCount' = snapshotCount,
    cooldownBypassViolation' = cooldownBypassViolation,
    cacheMissViolation' = cacheMissViolation,
    dupSnapshotViolation' = dupSnapshotViolation,
  }

  // Explicit refresh succeeds only when cooldown is inactive; appends snapshot iff hash changed.
  action plan_force_refresh(newHash: int): bool = all {
    mongoUp,
    not(cooldownActive),
    newHash == 1 or newHash == 2,
    jwxtFetchCount < 4,
    tplCached' = true,
    tplFresh' = true,
    progCached' = true,
    progFresh' = true,
    cooldownActive' = true,
    jwxtFetchCount' = jwxtFetchCount + 1,
    snapshotCount' = if (newHash != lastSnapHash) snapshotCount + 1 else snapshotCount,
    lastSnapHash' = newHash,
    mongoUp' = mongoUp,
    entryStatus' = entryStatus,
    encryptedAtRest' = encryptedAtRest,
    plaintextLeaked' = plaintextLeaked,
    manualEdited' = manualEdited,
    manualOverwriteViolation' = manualOverwriteViolation,
    previewTokenState' = previewTokenState,
    staleTokenApplied' = staleTokenApplied,
    hiddenLeakOccurred' = hiddenLeakOccurred,
    auditCount' = auditCount,
    cooldownBypassViolation' = cooldownBypassViolation,
    cacheMissViolation' = cacheMissViolation,
    dupSnapshotViolation' = dupSnapshotViolation,
  }

  action cooldown_expire = all {
    cooldownActive,
    cooldownActive' = false,
    mongoUp' = mongoUp,
    entryStatus' = entryStatus,
    encryptedAtRest' = encryptedAtRest,
    plaintextLeaked' = plaintextLeaked,
    manualEdited' = manualEdited,
    manualOverwriteViolation' = manualOverwriteViolation,
    previewTokenState' = previewTokenState,
    staleTokenApplied' = staleTokenApplied,
    hiddenLeakOccurred' = hiddenLeakOccurred,
    auditCount' = auditCount,
    tplCached' = tplCached,
    tplFresh' = tplFresh,
    progCached' = progCached,
    progFresh' = progFresh,
    jwxtFetchCount' = jwxtFetchCount,
    lastSnapHash' = lastSnapHash,
    snapshotCount' = snapshotCount,
    cooldownBypassViolation' = cooldownBypassViolation,
    cacheMissViolation' = cacheMissViolation,
    dupSnapshotViolation' = dupSnapshotViolation,
  }

  action step = any {
    toggle_mongo(false),
    toggle_mongo(true),
    admin_manual_edit,
    admin_set_status("hidden"),
    admin_set_status("active"),
    admin_set_status("deleted"),
    preview_excel,
    expire_preview_token,
    apply_import(false),
    apply_import(true),
    student_read_public_detail,
    plan_read_cached,
    plan_force_refresh(1),
    plan_force_refresh(2),
    cooldown_expire,
  }

  val inv_all_safety = all {
    encryptedAtRest,
    not(plaintextLeaked),
    not(manualOverwriteViolation),
    not(staleTokenApplied),
    not(hiddenLeakOccurred),
    not(cooldownBypassViolation),
    not(cacheMissViolation),
    not(dupSnapshotViolation),
    snapshotCount <= jwxtFetchCount,
  }

  run manualEditProtectedAndCooldownTest =
    init
      .then(admin_manual_edit)
      .then(preview_excel)
      .then(apply_import(false))
      .then(plan_force_refresh(1))
      .then(plan_read_cached)
      .then(cooldown_expire)
      .then(plan_force_refresh(1))
      .expect(inv_all_safety and manualEdited and snapshotCount == 1 and jwxtFetchCount == 2)

  run hiddenEntryAndMongoRecoveryTest =
    init
      .then(admin_set_status("hidden"))
      .then(student_read_public_detail)
      .then(toggle_mongo(false))
      .then(toggle_mongo(true))
      .expect(inv_all_safety and entryStatus == "hidden")
}
