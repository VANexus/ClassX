---- MODULE admin_ops_fair ----
EXTENDS admin_ops

vars == <<
  role0, role1, role2, dis0, dis1, dis2,
  dispatchPaused, maintenanceMode, jobStatus, auditCount,
  bootstrapHarmViolation, lastAdminViolation, selfHarmViolation,
  pausedClaimViolation, maintenanceWriteViolation, auditSkipViolation
>>

StateConstraint ==
  auditCount <= 4

pause_recover ==
  dispatchPaused /\ admin_toggle_pause

FairSpec ==
  q_init
    /\ [][q_step]_vars
    /\ WF_vars(pause_recover)

live_pause_eventually_clears ==
  [](dispatchPaused => <>~dispatchPaused \/ auditCount >= 4)
====
