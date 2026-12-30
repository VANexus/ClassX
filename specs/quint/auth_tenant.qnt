// -*- mode: Quint; -*-
// SOCL-X Formal Spec 4: Verified Identity Binding, Multi-Tenant Isolation, Invites & Kick
module auth_tenant {
  pure val USERS: Set[str] = Set("admin", "s1", "s2")
  pure val ADMINS: Set[str] = Set("admin")

  type UserRec = {
    enrolled: bool,
    role: str,
    disabled: bool,
    activeSessions: int,
    activeSse: int,
    activeJobs: int,
    boundStudentNo: str,
  }

  var users: str -> UserRec
  var inviteRemaining: int
  var inviteUsedBy: Set[str]
  var roundProbeUsers: Set[str]
  var lastLoginMismatchRejected: bool
  var lastCrossTenantRejected: bool

  pure def initUser(u: str): UserRec = {
    enrolled: u == "admin",
    role: if (ADMINS.contains(u)) "admin" else "user",
    disabled: false,
    activeSessions: if (u == "admin") 1 else 0,
    activeSse: 0,
    activeJobs: 0,
    boundStudentNo: if (u == "admin") "admin" else "",
  }

  action init = all {
    users' = USERS.mapBy(u => initUser(u)),
    inviteRemaining' = 1,
    inviteUsedBy' = Set(),
    roundProbeUsers' = Set(),
    lastLoginMismatchRejected' = false,
    lastCrossTenantRejected' = false,
  }

  // Pure JWXT identity binding: claimed studentNo MUST match verified profile
  action login_with_jwxt(verifiedId: str, claimedId: str, useInvite: bool): bool = {
    val u = users.get(verifiedId)
    val mismatch = claimedId != "" and claimedId != verifiedId
    val needInvite = not(u.enrolled) and not(ADMINS.contains(verifiedId))
    all {
      not(u.disabled),
      if (mismatch) all {
        lastLoginMismatchRejected' = true,
        users' = users,
        inviteRemaining' = inviteRemaining,
        inviteUsedBy' = inviteUsedBy,
      } else if (needInvite and (not(useInvite) or inviteRemaining <= 0)) all {
        lastLoginMismatchRejected' = false,
        users' = users,
        inviteRemaining' = inviteRemaining,
        inviteUsedBy' = inviteUsedBy,
      } else all {
        lastLoginMismatchRejected' = false,
        users' = users.set(verifiedId, {
          ...u,
          enrolled: true,
          activeSessions: u.activeSessions + 1,
          boundStudentNo: verifiedId,
        }),
        inviteRemaining' = if (needInvite) inviteRemaining - 1 else inviteRemaining,
        inviteUsedBy' = if (needInvite) inviteUsedBy.union(Set(verifiedId)) else inviteUsedBy,
      },
      roundProbeUsers' = roundProbeUsers,
      lastCrossTenantRejected' = lastCrossTenantRejected,
    }
  }

  action open_sse(u: str): bool = {
    val rec = users.get(u)
    all {
      rec.enrolled,
      not(rec.disabled),
      rec.activeSessions > 0,
      users' = users.set(u, { ...rec, activeSse: rec.activeSse + 1 }),
      inviteRemaining' = inviteRemaining,
      inviteUsedBy' = inviteUsedBy,
      roundProbeUsers' = roundProbeUsers,
      lastLoginMismatchRejected' = lastLoginMismatchRejected,
      lastCrossTenantRejected' = lastCrossTenantRejected,
    }
  }

  action create_job(actor: str, owner: str): bool = {
    val rec = users.get(actor)
    all {
      rec.enrolled,
      not(rec.disabled),
      rec.activeSessions > 0,
      if (actor != owner) all {
        lastCrossTenantRejected' = true,
        users' = users,
      } else all {
        lastCrossTenantRejected' = false,
        users' = users.set(actor, { ...rec, activeJobs: rec.activeJobs + 1 }),
      },
      inviteRemaining' = inviteRemaining,
      inviteUsedBy' = inviteUsedBy,
      roundProbeUsers' = roundProbeUsers,
      lastLoginMismatchRejected' = lastLoginMismatchRejected,
    }
  }

  // Global round probing MUST only borrow active admin sessions
  action probe_global_round(u: str): bool = {
    val rec = users.get(u)
    all {
      rec.enrolled,
      not(rec.disabled),
      rec.role == "admin",
      rec.activeSessions > 0,
      roundProbeUsers' = roundProbeUsers.union(Set(u)),
      users' = users,
      inviteRemaining' = inviteRemaining,
      inviteUsedBy' = inviteUsedBy,
      lastLoginMismatchRejected' = lastLoginMismatchRejected,
      lastCrossTenantRejected' = lastCrossTenantRejected,
    }
  }

  // Admin kick atomically disables user, clears sessions, SSE streams, and active jobs
  action admin_kick(admin: str, target: str): bool = {
    val a = users.get(admin)
    val t = users.get(target)
    all {
      a.role == "admin",
      not(a.disabled),
      admin != target,
      t.enrolled,
      users' = users.set(target, {
        ...t,
        disabled: true,
        activeSessions: 0,
        activeSse: 0,
        activeJobs: 0,
      }),
      inviteRemaining' = inviteRemaining,
      inviteUsedBy' = inviteUsedBy,
      roundProbeUsers' = roundProbeUsers,
      lastLoginMismatchRejected' = lastLoginMismatchRejected,
      lastCrossTenantRejected' = lastCrossTenantRejected,
    }
  }

  action step = any {
    nondet v = USERS.oneOf()
    nondet c = USERS.oneOf()
    any {
      login_with_jwxt(v, v, true),
      login_with_jwxt(v, v, false),
      login_with_jwxt(v, c, true),
      open_sse(v),
      create_job(v, c),
      probe_global_round(v),
      admin_kick(v, c),
    },
  }

  // ---------- Safety Invariants ----------

  val inv_identity_matches_verified_profile: bool =
    USERS.forall(u => {
      val rec = users.get(u)
      rec.enrolled implies rec.boundStudentNo == u
    })

  val inv_admin_only_privileged_ops: bool =
    USERS.forall(u => {
      val rec = users.get(u)
      (rec.role == "admin") implies ADMINS.contains(u)
    })

  val inv_kicked_user_zero_active_surface: bool =
    USERS.forall(u => {
      val rec = users.get(u)
      rec.disabled implies (rec.activeSessions == 0 and rec.activeSse == 0 and rec.activeJobs == 0)
    })

  val inv_invite_atomic_consumption: bool =
    inviteRemaining >= 0 and (inviteRemaining + inviteUsedBy.size() == 1)

  val inv_round_probe_admin_sessions_only: bool =
    roundProbeUsers.forall(u => ADMINS.contains(u))

  val inv_all_safety: bool = all {
    inv_identity_matches_verified_profile,
    inv_admin_only_privileged_ops,
    inv_kicked_user_zero_active_surface,
    inv_invite_atomic_consumption,
    inv_round_probe_admin_sessions_only,
  }

  // ---------- Unit Tests ----------
  run spoofedStudentNoRejectedTest = {
    init
      .then(login_with_jwxt("s1", "admin", true))
      .expect(all {
        lastLoginMismatchRejected,
        users.get("s1").activeSessions == 0,
        inviteRemaining == 1,
        inv_all_safety,
      })
  }

  run kickClearsAllSurfaceTest = {
    init
      .then(login_with_jwxt("s1", "s1", true))
      .then(open_sse("s1"))
      .then(create_job("s1", "s1"))
      .then(admin_kick("admin", "s1"))
      .expect(all {
        users.get("s1").disabled,
        users.get("s1").activeSessions == 0,
        users.get("s1").activeSse == 0,
        users.get("s1").activeJobs == 0,
        inv_all_safety,
      })
  }
}
