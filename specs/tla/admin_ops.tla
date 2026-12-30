------------------------------- MODULE admin_ops -------------------------------

EXTENDS Integers, Sequences, FiniteSets, TLC, Apalache, Variants

VARIABLE
  (*
    @type: Bool;
  *)
  dis1

VARIABLE
  (*
    @type: Bool;
  *)
  dis2

VARIABLE
  (*
    @type: Bool;
  *)
  dispatchPaused

VARIABLE
  (*
    @type: Bool;
  *)
  maintenanceMode

VARIABLE
  (*
    @type: Str;
  *)
  jobStatus

VARIABLE
  (*
    @type: Str;
  *)
  role0

VARIABLE
  (*
    @type: Int;
  *)
  auditCount

VARIABLE
  (*
    @type: Bool;
  *)
  bootstrapHarmViolation

VARIABLE
  (*
    @type: Bool;
  *)
  lastAdminViolation

VARIABLE
  (*
    @type: Bool;
  *)
  selfHarmViolation

VARIABLE
  (*
    @type: Bool;
  *)
  pausedClaimViolation

VARIABLE
  (*
    @type: Bool;
  *)
  maintenanceWriteViolation

VARIABLE
  (*
    @type: Bool;
  *)
  auditSkipViolation

VARIABLE
  (*
    @type: Str;
  *)
  role1

VARIABLE
  (*
    @type: Str;
  *)
  role2

VARIABLE
  (*
    @type: Bool;
  *)
  dis0

(*
  @type: ((Str, Str, Str, Bool, Bool, Bool) => Int);
*)
activeAdminCount(r0_75, r1_75, r2_75, d0_75, d1_75, d2_75) ==
  ((IF r0_75 = "admin" /\ ~d0_75 THEN 1 ELSE 0)
    + (IF r1_75 = "admin" /\ ~d1_75 THEN 1 ELSE 0))
    + (IF r2_75 = "admin" /\ ~d2_75 THEN 1 ELSE 0)

(*
  @type: (() => Bool);
*)
init ==
  role0 = "admin"
    /\ role1 = "user"
    /\ role2 = "user"
    /\ dis0 = FALSE
    /\ dis1 = FALSE
    /\ dis2 = FALSE
    /\ dispatchPaused = FALSE
    /\ maintenanceMode = FALSE
    /\ jobStatus = "armed"
    /\ auditCount = 0
    /\ bootstrapHarmViolation = FALSE
    /\ lastAdminViolation = FALSE
    /\ selfHarmViolation = FALSE
    /\ pausedClaimViolation = FALSE
    /\ maintenanceWriteViolation = FALSE
    /\ auditSkipViolation = FALSE

(*
  @type: ((Str) => Bool);
*)
admin_unban(target_461) ==
  ((target_461 = "u1" /\ dis1) \/ (target_461 = "u2" /\ dis2))
    /\ auditCount < 6
    /\ role0' = role0
    /\ role1' = role1
    /\ role2' = role2
    /\ dis0' = dis0
    /\ dis1' = (IF target_461 = "u1" THEN FALSE ELSE dis1)
    /\ dis2' = (IF target_461 = "u2" THEN FALSE ELSE dis2)
    /\ dispatchPaused' = dispatchPaused
    /\ maintenanceMode' = maintenanceMode
    /\ jobStatus' = jobStatus
    /\ auditCount' = auditCount + 1
    /\ bootstrapHarmViolation' = bootstrapHarmViolation
    /\ lastAdminViolation' = lastAdminViolation
    /\ selfHarmViolation' = selfHarmViolation
    /\ pausedClaimViolation' = pausedClaimViolation
    /\ maintenanceWriteViolation' = maintenanceWriteViolation
    /\ auditSkipViolation' = auditSkipViolation

(*
  @type: (() => Bool);
*)
admin_toggle_pause ==
  auditCount < 6
    /\ dispatchPaused' = (~dispatchPaused)
    /\ role0' = role0
    /\ role1' = role1
    /\ role2' = role2
    /\ dis0' = dis0
    /\ dis1' = dis1
    /\ dis2' = dis2
    /\ maintenanceMode' = maintenanceMode
    /\ jobStatus' = jobStatus
    /\ auditCount' = auditCount + 1
    /\ bootstrapHarmViolation' = bootstrapHarmViolation
    /\ lastAdminViolation' = lastAdminViolation
    /\ selfHarmViolation' = selfHarmViolation
    /\ pausedClaimViolation' = pausedClaimViolation
    /\ maintenanceWriteViolation' = maintenanceWriteViolation
    /\ auditSkipViolation' = auditSkipViolation

(*
  @type: (() => Bool);
*)
admin_toggle_maintenance ==
  auditCount < 6
    /\ maintenanceMode' = (~maintenanceMode)
    /\ role0' = role0
    /\ role1' = role1
    /\ role2' = role2
    /\ dis0' = dis0
    /\ dis1' = dis1
    /\ dis2' = dis2
    /\ dispatchPaused' = dispatchPaused
    /\ jobStatus' = jobStatus
    /\ auditCount' = auditCount + 1
    /\ bootstrapHarmViolation' = bootstrapHarmViolation
    /\ lastAdminViolation' = lastAdminViolation
    /\ selfHarmViolation' = selfHarmViolation
    /\ pausedClaimViolation' = pausedClaimViolation
    /\ maintenanceWriteViolation' = maintenanceWriteViolation
    /\ auditSkipViolation' = auditSkipViolation

(*
  @type: (() => Bool);
*)
student_write ==
  ~maintenanceMode
    /\ ~dis2
    /\ jobStatus = "draft"
    /\ jobStatus' = "armed"
    /\ role0' = role0
    /\ role1' = role1
    /\ role2' = role2
    /\ dis0' = dis0
    /\ dis1' = dis1
    /\ dis2' = dis2
    /\ dispatchPaused' = dispatchPaused
    /\ maintenanceMode' = maintenanceMode
    /\ auditCount' = auditCount
    /\ bootstrapHarmViolation' = bootstrapHarmViolation
    /\ lastAdminViolation' = lastAdminViolation
    /\ selfHarmViolation' = selfHarmViolation
    /\ pausedClaimViolation' = pausedClaimViolation
    /\ maintenanceWriteViolation' = maintenanceWriteViolation
    /\ auditSkipViolation' = auditSkipViolation

(*
  @type: (() => Bool);
*)
scheduler_claim ==
  ~dispatchPaused
    /\ jobStatus = "armed"
    /\ jobStatus' = "running_preflight"
    /\ role0' = role0
    /\ role1' = role1
    /\ role2' = role2
    /\ dis0' = dis0
    /\ dis1' = dis1
    /\ dis2' = dis2
    /\ dispatchPaused' = dispatchPaused
    /\ maintenanceMode' = maintenanceMode
    /\ auditCount' = auditCount
    /\ bootstrapHarmViolation' = bootstrapHarmViolation
    /\ lastAdminViolation' = lastAdminViolation
    /\ selfHarmViolation' = selfHarmViolation
    /\ pausedClaimViolation' = pausedClaimViolation
    /\ maintenanceWriteViolation' = maintenanceWriteViolation
    /\ auditSkipViolation' = auditSkipViolation

(*
  @type: (() => Bool);
*)
admin_force_cancel ==
  auditCount < 6
    /\ (jobStatus = "armed" \/ jobStatus = "running_preflight")
    /\ jobStatus' = "cancelled"
    /\ auditCount' = auditCount + 1
    /\ role0' = role0
    /\ role1' = role1
    /\ role2' = role2
    /\ dis0' = dis0
    /\ dis1' = dis1
    /\ dis2' = dis2
    /\ dispatchPaused' = dispatchPaused
    /\ maintenanceMode' = maintenanceMode
    /\ bootstrapHarmViolation' = bootstrapHarmViolation
    /\ lastAdminViolation' = lastAdminViolation
    /\ selfHarmViolation' = selfHarmViolation
    /\ pausedClaimViolation' = pausedClaimViolation
    /\ maintenanceWriteViolation' = maintenanceWriteViolation
    /\ auditSkipViolation' = auditSkipViolation

(*
  @type: (() => Bool);
*)
done_stutter ==
  auditCount >= 6
    /\ role0' = role0
    /\ role1' = role1
    /\ role2' = role2
    /\ dis0' = dis0
    /\ dis1' = dis1
    /\ dis2' = dis2
    /\ dispatchPaused' = dispatchPaused
    /\ maintenanceMode' = maintenanceMode
    /\ jobStatus' = jobStatus
    /\ auditCount' = auditCount
    /\ bootstrapHarmViolation' = bootstrapHarmViolation
    /\ lastAdminViolation' = lastAdminViolation
    /\ selfHarmViolation' = selfHarmViolation
    /\ pausedClaimViolation' = pausedClaimViolation
    /\ maintenanceWriteViolation' = maintenanceWriteViolation
    /\ auditSkipViolation' = auditSkipViolation

(*
  @type: (() => Bool);
*)
inv_bootstrap_protected == role0 = "admin" /\ ~dis0

(*
  @type: (() => Bool);
*)
inv_no_violations ==
  ((((~bootstrapHarmViolation /\ ~lastAdminViolation) /\ ~selfHarmViolation)
        /\ ~pausedClaimViolation)
      /\ ~maintenanceWriteViolation)
    /\ ~auditSkipViolation

(*
  @type: (() => Bool);
*)
inv_audit_nonneg == auditCount >= 0

(*
  @type: ((Str, Str, Str) => Bool);
*)
admin_set_role(actor_270, target_270, nextRole_270) ==
  (actor_270 = "u0" \/ ((actor_270 = "u1" /\ role1 = "admin") /\ ~dis1))
    /\ ((target_270 = "u0" \/ target_270 = "u1") \/ target_270 = "u2")
    /\ (nextRole_270 = "admin" \/ nextRole_270 = "user")
    /\ ~(actor_270 = target_270 /\ nextRole_270 = "user")
    /\ ~(target_270 = "u0" /\ nextRole_270 = "user")
    /\ auditCount < 6
    /\ (LET (*
      @type: (() => Str);
    *)
    nr0 == IF target_270 = "u0" THEN nextRole_270 ELSE role0
    IN
    LET (*
      @type: (() => Str);
    *)
    nr1 == IF target_270 = "u1" THEN nextRole_270 ELSE role1
    IN
    LET (*
      @type: (() => Str);
    *)
    nr2 == IF target_270 = "u2" THEN nextRole_270 ELSE role2
    IN
    activeAdminCount((nr0), (nr1), (nr2), dis0, dis1, dis2) >= 1
      /\ role0' = nr0
      /\ role1' = nr1
      /\ role2' = nr2
      /\ dis0' = dis0
      /\ dis1' = dis1
      /\ dis2' = dis2
      /\ dispatchPaused' = dispatchPaused
      /\ maintenanceMode' = maintenanceMode
      /\ jobStatus' = jobStatus
      /\ auditCount' = auditCount + 1
      /\ bootstrapHarmViolation' = bootstrapHarmViolation
      /\ lastAdminViolation' = lastAdminViolation
      /\ selfHarmViolation' = selfHarmViolation
      /\ pausedClaimViolation' = pausedClaimViolation
      /\ maintenanceWriteViolation' = maintenanceWriteViolation
      /\ auditSkipViolation' = auditSkipViolation)

(*
  @type: ((Str, Str) => Bool);
*)
admin_kick(actor_381, target_381) ==
  (actor_381 = "u0" \/ ((actor_381 = "u1" /\ role1 = "admin") /\ ~dis1))
    /\ (target_381 = "u1" \/ target_381 = "u2")
    /\ actor_381 /= target_381
    /\ auditCount < 6
    /\ (LET (*
      @type: (() => Bool);
    *)
    nd1 == IF target_381 = "u1" THEN TRUE ELSE dis1
    IN
    LET (*
      @type: (() => Bool);
    *)
    nd2 == IF target_381 = "u2" THEN TRUE ELSE dis2
    IN
    activeAdminCount(role0, role1, role2, dis0, (nd1), (nd2)) >= 1
      /\ role0' = role0
      /\ role1' = role1
      /\ role2' = role2
      /\ dis0' = dis0
      /\ dis1' = nd1
      /\ dis2' = nd2
      /\ dispatchPaused' = dispatchPaused
      /\ maintenanceMode' = maintenanceMode
      /\ jobStatus' = jobStatus
      /\ auditCount' = auditCount + 1
      /\ bootstrapHarmViolation' = bootstrapHarmViolation
      /\ lastAdminViolation' = lastAdminViolation
      /\ selfHarmViolation' = selfHarmViolation
      /\ pausedClaimViolation' = pausedClaimViolation
      /\ maintenanceWriteViolation' = maintenanceWriteViolation
      /\ auditSkipViolation' = auditSkipViolation)

(*
  @type: (() => Bool);
*)
inv_at_least_one_admin ==
  activeAdminCount(role0, role1, role2, dis0, dis1, dis2) >= 1

(*
  @type: (() => Bool);
*)
step ==
  admin_set_role("u0", "u1", "admin")
    \/ admin_set_role("u0", "u1", "user")
    \/ admin_set_role("u1", "u2", "admin")
    \/ admin_set_role("u1", "u2", "user")
    \/ admin_kick("u0", "u1")
    \/ admin_kick("u0", "u2")
    \/ admin_unban("u1")
    \/ admin_unban("u2")
    \/ admin_toggle_pause
    \/ admin_toggle_maintenance
    \/ student_write
    \/ scheduler_claim
    \/ admin_force_cancel
    \/ done_stutter

(*
  @type: (() => Bool);
*)
inv_all_safety ==
  ((inv_bootstrap_protected /\ inv_at_least_one_admin) /\ inv_no_violations)
    /\ inv_audit_nonneg

(*
  @type: (() => Bool);
*)
q_init == init

(*
  @type: (() => Bool);
*)
q_step == step

================================================================================
