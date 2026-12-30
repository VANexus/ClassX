---- MODULE auth_tenant_fair ----
EXTENDS auth_tenant

vars == <<users, inviteRemaining, inviteUsedBy, roundProbeUsers, lastLoginMismatchRejected, lastCrossTenantRejected>>

StateConstraint ==
  \A u \in USERS :
    users[u].activeSessions <= 2
      /\ users[u].activeSse <= 1
      /\ users[u].activeJobs <= 1

FairSpec ==
  q_init
    /\ [][q_step]_vars
    /\ SF_vars(admin_kick("admin", "s1"))
    /\ SF_vars(admin_kick("admin", "s2"))

live_kicked_stays_zero ==
  [](\A u \in USERS :
    users[u].disabled =>
      (users[u].activeSessions = 0 /\ users[u].activeSse = 0 /\ users[u].activeJobs = 0))

live_enrolled_eventually_kickable ==
  \A u \in {"s1", "s2"} :
    [](users[u].enrolled => <>users[u].disabled)
====
