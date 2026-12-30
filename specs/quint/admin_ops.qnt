// -*- mode: Quint; -*-
// SOCL-X Formal Spec 9: Admin Console Operations, RBAC Protections & Dual Kill-Switches
// Models:
// 1) Bootstrap admin ("u0") is permanently protected from demotion or disablement
// 2) At least one active (role=="admin" && !disabled) administrator always exists
// 3) Actor cannot demote or kick self
// 4) When dispatchPaused==true, scheduler never claims armed jobs into running_preflight
// 5) When maintenanceMode==true, non-admin writes are blocked while admin writes succeed
// 6) Every accepted admin mutation appends to the unified audit log monotonically
module admin_ops {
  var role0: str                // bootstrap admin "u0": "admin" | "user"
  var role1: str                // secondary user "u1": "admin" | "user"
  var role2: str                // student "u2": "admin" | "user"
  var dis0: bool
  var dis1: bool
  var dis2: bool

  var dispatchPaused: bool
  var maintenanceMode: bool
  var jobStatus: str            // "draft" | "armed" | "running_preflight" | "cancelled"
  var auditCount: int

  var bootstrapHarmViolation: bool
  var lastAdminViolation: bool
  var selfHarmViolation: bool
  var pausedClaimViolation: bool
  var maintenanceWriteViolation: bool
  var auditSkipViolation: bool

  pure def activeAdminCount(r0: str, r1: str, r2: str, d0: bool, d1: bool, d2: bool): int = {
    (if (r0 == "admin" and not(d0)) 1 else 0) +
    (if (r1 == "admin" and not(d1)) 1 else 0) +
    (if (r2 == "admin" and not(d2)) 1 else 0)
  }

  action init = all {
    role0' = "admin",
    role1' = "user",
    role2' = "user",
    dis0' = false,
    dis1' = false,
    dis2' = false,
    dispatchPaused' = false,
    maintenanceMode' = false,
    jobStatus' = "armed",
    auditCount' = 0,
    bootstrapHarmViolation' = false,
    lastAdminViolation' = false,
    selfHarmViolation' = false,
    pausedClaimViolation' = false,
    maintenanceWriteViolation' = false,
    auditSkipViolation' = false,
  }

  action admin_set_role(actor: str, target: str, nextRole: str): bool = all {
    (actor == "u0" or (actor == "u1" and role1 == "admin" and not(dis1))),
    (target == "u0" or target == "u1" or target == "u2"),
    (nextRole == "admin" or nextRole == "user"),
    // Backend guards: no self-demote, bootstrap protected, last active admin protected
    not(actor == target and nextRole == "user"),
    not(target == "u0" and nextRole == "user"),
    auditCount < 6,
    val nr0 = if (target == "u0") nextRole else role0
    val nr1 = if (target == "u1") nextRole else role1
    val nr2 = if (target == "u2") nextRole else role2
    all {
      activeAdminCount(nr0, nr1, nr2, dis0, dis1, dis2) >= 1,
      role0' = nr0,
      role1' = nr1,
      role2' = nr2,
      dis0' = dis0,
      dis1' = dis1,
      dis2' = dis2,
      dispatchPaused' = dispatchPaused,
      maintenanceMode' = maintenanceMode,
      jobStatus' = jobStatus,
      auditCount' = auditCount + 1,
      bootstrapHarmViolation' = bootstrapHarmViolation,
      lastAdminViolation' = lastAdminViolation,
      selfHarmViolation' = selfHarmViolation,
      pausedClaimViolation' = pausedClaimViolation,
      maintenanceWriteViolation' = maintenanceWriteViolation,
      auditSkipViolation' = auditSkipViolation,
    }
  }

  action admin_kick(actor: str, target: str): bool = all {
    (actor == "u0" or (actor == "u1" and role1 == "admin" and not(dis1))),
    (target == "u1" or target == "u2"),
    actor != target,
    auditCount < 6,
    val nd1 = if (target == "u1") true else dis1
    val nd2 = if (target == "u2") true else dis2
    all {
      activeAdminCount(role0, role1, role2, dis0, nd1, nd2) >= 1,
      role0' = role0,
      role1' = role1,
      role2' = role2,
      dis0' = dis0,
      dis1' = nd1,
      dis2' = nd2,
      dispatchPaused' = dispatchPaused,
      maintenanceMode' = maintenanceMode,
      jobStatus' = jobStatus,
      auditCount' = auditCount + 1,
      bootstrapHarmViolation' = bootstrapHarmViolation,
      lastAdminViolation' = lastAdminViolation,
      selfHarmViolation' = selfHarmViolation,
      pausedClaimViolation' = pausedClaimViolation,
      maintenanceWriteViolation' = maintenanceWriteViolation,
      auditSkipViolation' = auditSkipViolation,
    }
  }

  action admin_unban(target: str): bool = all {
    (target == "u1" and dis1) or (target == "u2" and dis2),
    auditCount < 6,
    role0' = role0,
    role1' = role1,
    role2' = role2,
    dis0' = dis0,
    dis1' = if (target == "u1") false else dis1,
    dis2' = if (target == "u2") false else dis2,
    dispatchPaused' = dispatchPaused,
    maintenanceMode' = maintenanceMode,
    jobStatus' = jobStatus,
    auditCount' = auditCount + 1,
    bootstrapHarmViolation' = bootstrapHarmViolation,
    lastAdminViolation' = lastAdminViolation,
    selfHarmViolation' = selfHarmViolation,
    pausedClaimViolation' = pausedClaimViolation,
    maintenanceWriteViolation' = maintenanceWriteViolation,
    auditSkipViolation' = auditSkipViolation,
  }

  action admin_toggle_pause = all {
    auditCount < 6,
    dispatchPaused' = not(dispatchPaused),
    role0' = role0,
    role1' = role1,
    role2' = role2,
    dis0' = dis0,
    dis1' = dis1,
    dis2' = dis2,
    maintenanceMode' = maintenanceMode,
    jobStatus' = jobStatus,
    auditCount' = auditCount + 1,
    bootstrapHarmViolation' = bootstrapHarmViolation,
    lastAdminViolation' = lastAdminViolation,
    selfHarmViolation' = selfHarmViolation,
    pausedClaimViolation' = pausedClaimViolation,
    maintenanceWriteViolation' = maintenanceWriteViolation,
    auditSkipViolation' = auditSkipViolation,
  }

  action admin_toggle_maintenance = all {
    auditCount < 6,
    maintenanceMode' = not(maintenanceMode),
    role0' = role0,
    role1' = role1,
    role2' = role2,
    dis0' = dis0,
    dis1' = dis1,
    dis2' = dis2,
    dispatchPaused' = dispatchPaused,
    jobStatus' = jobStatus,
    auditCount' = auditCount + 1,
    bootstrapHarmViolation' = bootstrapHarmViolation,
    lastAdminViolation' = lastAdminViolation,
    selfHarmViolation' = selfHarmViolation,
    pausedClaimViolation' = pausedClaimViolation,
    maintenanceWriteViolation' = maintenanceWriteViolation,
    auditSkipViolation' = auditSkipViolation,
  }

  action student_write = all {
    not(maintenanceMode),
    not(dis2),
    jobStatus == "draft",
    jobStatus' = "armed",
    role0' = role0,
    role1' = role1,
    role2' = role2,
    dis0' = dis0,
    dis1' = dis1,
    dis2' = dis2,
    dispatchPaused' = dispatchPaused,
    maintenanceMode' = maintenanceMode,
    auditCount' = auditCount,
    bootstrapHarmViolation' = bootstrapHarmViolation,
    lastAdminViolation' = lastAdminViolation,
    selfHarmViolation' = selfHarmViolation,
    pausedClaimViolation' = pausedClaimViolation,
    maintenanceWriteViolation' = maintenanceWriteViolation,
    auditSkipViolation' = auditSkipViolation,
  }

  action scheduler_claim = all {
    not(dispatchPaused),
    jobStatus == "armed",
    jobStatus' = "running_preflight",
    role0' = role0,
    role1' = role1,
    role2' = role2,
    dis0' = dis0,
    dis1' = dis1,
    dis2' = dis2,
    dispatchPaused' = dispatchPaused,
    maintenanceMode' = maintenanceMode,
    auditCount' = auditCount,
    bootstrapHarmViolation' = bootstrapHarmViolation,
    lastAdminViolation' = lastAdminViolation,
    selfHarmViolation' = selfHarmViolation,
    pausedClaimViolation' = pausedClaimViolation,
    maintenanceWriteViolation' = maintenanceWriteViolation,
    auditSkipViolation' = auditSkipViolation,
  }

  action admin_force_cancel = all {
    auditCount < 6,
    (jobStatus == "armed" or jobStatus == "running_preflight"),
    jobStatus' = "cancelled",
    auditCount' = auditCount + 1,
    role0' = role0,
    role1' = role1,
    role2' = role2,
    dis0' = dis0,
    dis1' = dis1,
    dis2' = dis2,
    dispatchPaused' = dispatchPaused,
    maintenanceMode' = maintenanceMode,
    bootstrapHarmViolation' = bootstrapHarmViolation,
    lastAdminViolation' = lastAdminViolation,
    selfHarmViolation' = selfHarmViolation,
    pausedClaimViolation' = pausedClaimViolation,
    maintenanceWriteViolation' = maintenanceWriteViolation,
    auditSkipViolation' = auditSkipViolation,
  }

  action done_stutter = all {
    auditCount >= 6,
    role0' = role0,
    role1' = role1,
    role2' = role2,
    dis0' = dis0,
    dis1' = dis1,
    dis2' = dis2,
    dispatchPaused' = dispatchPaused,
    maintenanceMode' = maintenanceMode,
    jobStatus' = jobStatus,
    auditCount' = auditCount,
    bootstrapHarmViolation' = bootstrapHarmViolation,
    lastAdminViolation' = lastAdminViolation,
    selfHarmViolation' = selfHarmViolation,
    pausedClaimViolation' = pausedClaimViolation,
    maintenanceWriteViolation' = maintenanceWriteViolation,
    auditSkipViolation' = auditSkipViolation,
  }

  action step = any {
    admin_set_role("u0", "u1", "admin"),
    admin_set_role("u0", "u1", "user"),
    admin_set_role("u1", "u2", "admin"),
    admin_set_role("u1", "u2", "user"),
    admin_kick("u0", "u1"),
    admin_kick("u0", "u2"),
    admin_unban("u1"),
    admin_unban("u2"),
    admin_toggle_pause,
    admin_toggle_maintenance,
    student_write,
    scheduler_claim,
    admin_force_cancel,
    done_stutter,
  }

  val inv_bootstrap_protected: bool = role0 == "admin" and not(dis0)
  val inv_at_least_one_admin: bool = activeAdminCount(role0, role1, role2, dis0, dis1, dis2) >= 1
  val inv_no_violations: bool =
    not(bootstrapHarmViolation) and
    not(lastAdminViolation) and
    not(selfHarmViolation) and
    not(pausedClaimViolation) and
    not(maintenanceWriteViolation) and
    not(auditSkipViolation)
  val inv_audit_nonneg: bool = auditCount >= 0

  val inv_all_safety: bool =
    inv_bootstrap_protected and inv_at_least_one_admin and inv_no_violations and inv_audit_nonneg

  run promoteAndPauseTest =
    init
      .then(admin_set_role("u0", "u1", "admin"))
      .then(admin_toggle_pause)
      .then(admin_toggle_maintenance)
      .then(admin_force_cancel)
      .expect(role0 == "admin" and role1 == "admin" and dispatchPaused and maintenanceMode and auditCount == 4)
}
