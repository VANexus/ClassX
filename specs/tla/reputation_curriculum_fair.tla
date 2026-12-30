---- MODULE reputation_curriculum_fair ----
EXTENDS reputation_curriculum

vars == <<
  mongoUp, entryStatus, encryptedAtRest, plaintextLeaked, manualEdited,
  manualOverwriteViolation, previewTokenState, staleTokenApplied,
  hiddenLeakOccurred, auditCount, tplCached, tplFresh, progCached, progFresh,
  cooldownActive, jwxtFetchCount, lastSnapHash, snapshotCount,
  cooldownBypassViolation, cacheMissViolation, dupSnapshotViolation
>>

StateConstraint ==
  auditCount <= 3 /\ jwxtFetchCount <= 2

FairSpec ==
  q_init
    /\ [][q_step]_vars
    /\ WF_vars(cooldown_expire)

live_cooldown_eventually_expires ==
  [](cooldownActive => <>~cooldownActive)
====
