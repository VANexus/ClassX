------------------------------ MODULE auth_tenant ------------------------------

EXTENDS Integers, Sequences, FiniteSets, TLC, Apalache, Variants

(*
  @type: (() => Set(Str));
*)
ADMINS == {"admin"}

VARIABLE
  (*
    @type: Int;
  *)
  inviteRemaining

VARIABLE
  (*
    @type: Set(Str);
  *)
  inviteUsedBy

VARIABLE
  (*
    @type: Set(Str);
  *)
  roundProbeUsers

VARIABLE
  (*
    @type: Bool;
  *)
  lastLoginMismatchRejected

VARIABLE
  (*
    @type: Bool;
  *)
  lastCrossTenantRejected

(*
  @type: (() => Set(Str));
*)
USERS == { "admin", "s1", "s2" }

VARIABLE
  (*
    @type: (Str -> { activeJobs: Int, activeSessions: Int, activeSse: Int, boundStudentNo: Str, disabled: Bool, enrolled: Bool, role: Str });
  *)
  users

(*
  @type: (() => Bool);
*)
inv_invite_atomic_consumption ==
  inviteRemaining >= 0 /\ inviteRemaining + Cardinality(inviteUsedBy) = 1

(*
  @type: (() => Bool);
*)
inv_round_probe_admin_sessions_only ==
  \A u_576 \in roundProbeUsers: u_576 \in ADMINS

(*
  @type: ((Str) => { activeJobs: Int, activeSessions: Int, activeSse: Int, boundStudentNo: Str, disabled: Bool, enrolled: Bool, role: Str });
*)
initUser(u_73) ==
  [enrolled |-> u_73 = "admin",
    role |-> IF u_73 \in ADMINS THEN "admin" ELSE "user",
    disabled |-> FALSE,
    activeSessions |-> IF u_73 = "admin" THEN 1 ELSE 0,
    activeSse |-> 0,
    activeJobs |-> 0,
    boundStudentNo |-> IF u_73 = "admin" THEN "admin" ELSE ""]

(*
  @type: ((Str) => Bool);
*)
open_sse(u_271) ==
  LET (*
    @type: (() => { activeJobs: Int, activeSessions: Int, activeSse: Int, boundStudentNo: Str, disabled: Bool, enrolled: Bool, role: Str });
  *)
  rec == users[u_271]
  IN
  (rec)["enrolled"]
    /\ ~((rec)["disabled"])
    /\ (rec)["activeSessions"] > 0
    /\ users'
      := [
        users EXCEPT
          ![u_271] = [ (rec) EXCEPT !["activeSse"] = (rec)["activeSse"] + 1 ]
      ]
    /\ inviteRemaining' := inviteRemaining
    /\ inviteUsedBy' := inviteUsedBy
    /\ roundProbeUsers' := roundProbeUsers
    /\ lastLoginMismatchRejected' := lastLoginMismatchRejected
    /\ lastCrossTenantRejected' := lastCrossTenantRejected

(*
  @type: ((Str, Str) => Bool);
*)
create_job(actor_336, owner_336) ==
  LET (*
    @type: (() => { activeJobs: Int, activeSessions: Int, activeSse: Int, boundStudentNo: Str, disabled: Bool, enrolled: Bool, role: Str });
  *)
  rec == users[actor_336]
  IN
  (rec)["enrolled"]
    /\ ~((rec)["disabled"])
    /\ (rec)["activeSessions"] > 0
    /\ (IF actor_336 /= owner_336
    THEN lastCrossTenantRejected' := TRUE /\ users' := users
    ELSE lastCrossTenantRejected' := FALSE
      /\ users'
        := [
          users EXCEPT
            ![actor_336] =
              [ (rec) EXCEPT !["activeJobs"] = (rec)["activeJobs"] + 1 ]
        ])
    /\ inviteRemaining' := inviteRemaining
    /\ inviteUsedBy' := inviteUsedBy
    /\ roundProbeUsers' := roundProbeUsers
    /\ lastLoginMismatchRejected' := lastLoginMismatchRejected

(*
  @type: ((Str) => Bool);
*)
probe_global_round(u_385) ==
  LET (*
    @type: (() => { activeJobs: Int, activeSessions: Int, activeSse: Int, boundStudentNo: Str, disabled: Bool, enrolled: Bool, role: Str });
  *)
  rec == users[u_385]
  IN
  (rec)["enrolled"]
    /\ ~((rec)["disabled"])
    /\ (rec)["role"] = "admin"
    /\ (rec)["activeSessions"] > 0
    /\ roundProbeUsers' := roundProbeUsers \union {u_385}
    /\ users' := users
    /\ inviteRemaining' := inviteRemaining
    /\ inviteUsedBy' := inviteUsedBy
    /\ lastLoginMismatchRejected' := lastLoginMismatchRejected
    /\ lastCrossTenantRejected' := lastCrossTenantRejected

(*
  @type: ((Str, Str) => Bool);
*)
admin_kick(admin_451, target_451) ==
  LET (*
    @type: (() => { activeJobs: Int, activeSessions: Int, activeSse: Int, boundStudentNo: Str, disabled: Bool, enrolled: Bool, role: Str });
  *)
  a == users[admin_451]
  IN
  LET (*
    @type: (() => { activeJobs: Int, activeSessions: Int, activeSse: Int, boundStudentNo: Str, disabled: Bool, enrolled: Bool, role: Str });
  *)
  t == users[target_451]
  IN
  (a)["role"] = "admin"
    /\ ~((a)["disabled"])
    /\ admin_451 /= target_451
    /\ (t)["enrolled"]
    /\ users'
      := [
        users EXCEPT
          ![target_451] =
            [
              [
                [
                  [ (t) EXCEPT !["disabled"] = TRUE ] EXCEPT
                    !["activeSessions"] = 0
                ] EXCEPT
                  !["activeSse"] = 0
              ] EXCEPT
                !["activeJobs"] = 0
            ]
      ]
    /\ inviteRemaining' := inviteRemaining
    /\ inviteUsedBy' := inviteUsedBy
    /\ roundProbeUsers' := roundProbeUsers
    /\ lastLoginMismatchRejected' := lastLoginMismatchRejected
    /\ lastCrossTenantRejected' := lastCrossTenantRejected

(*
  @type: (() => Bool);
*)
inv_identity_matches_verified_profile ==
  \A u_503 \in USERS:
    LET (*
      @type: (() => { activeJobs: Int, activeSessions: Int, activeSse: Int, boundStudentNo: Str, disabled: Bool, enrolled: Bool, role: Str });
    *)
    rec == users[u_503]
    IN
    (rec)["enrolled"] => (rec)["boundStudentNo"] = u_503

(*
  @type: (() => Bool);
*)
inv_admin_only_privileged_ops ==
  \A u_523 \in USERS:
    LET (*
      @type: (() => { activeJobs: Int, activeSessions: Int, activeSse: Int, boundStudentNo: Str, disabled: Bool, enrolled: Bool, role: Str });
    *)
    rec == users[u_523]
    IN
    (rec)["role"] = "admin" => u_523 \in ADMINS

(*
  @type: (() => Bool);
*)
inv_kicked_user_zero_active_surface ==
  \A u_555 \in USERS:
    LET (*
      @type: (() => { activeJobs: Int, activeSessions: Int, activeSse: Int, boundStudentNo: Str, disabled: Bool, enrolled: Bool, role: Str });
    *)
    rec == users[u_555]
    IN
    (rec)["disabled"]
      => ((rec)["activeSessions"] = 0 /\ (rec)["activeSse"] = 0)
        /\ (rec)["activeJobs"] = 0

(*
  @type: ((Str, Str, Bool) => Bool);
*)
login_with_jwxt(verifiedId_220, claimedId_220, useInvite_220) ==
  LET (*
    @type: (() => { activeJobs: Int, activeSessions: Int, activeSse: Int, boundStudentNo: Str, disabled: Bool, enrolled: Bool, role: Str });
  *)
  u == users[verifiedId_220]
  IN
  LET (*
    @type: (() => Bool);
  *)
  mismatch == claimedId_220 /= "" /\ claimedId_220 /= verifiedId_220
  IN
  LET (*
    @type: (() => Bool);
  *)
  needInvite == ~((u)["enrolled"]) /\ ~(verifiedId_220 \in ADMINS)
  IN
  ~((u)["disabled"])
    /\ (IF mismatch
    THEN lastLoginMismatchRejected' := TRUE
      /\ users' := users
      /\ inviteRemaining' := inviteRemaining
      /\ inviteUsedBy' := inviteUsedBy
    ELSE IF needInvite /\ (~useInvite_220 \/ inviteRemaining <= 0)
    THEN lastLoginMismatchRejected' := FALSE
      /\ users' := users
      /\ inviteRemaining' := inviteRemaining
      /\ inviteUsedBy' := inviteUsedBy
    ELSE lastLoginMismatchRejected' := FALSE
      /\ users'
        := [
          users EXCEPT
            ![verifiedId_220] =
              [
                [
                  [ (u) EXCEPT !["enrolled"] = TRUE ] EXCEPT
                    !["activeSessions"] = (u)["activeSessions"] + 1
                ] EXCEPT
                  !["boundStudentNo"] = verifiedId_220
              ]
        ]
      /\ inviteRemaining'
        := (IF needInvite THEN inviteRemaining - 1 ELSE inviteRemaining)
      /\ inviteUsedBy'
        := (IF needInvite
        THEN inviteUsedBy \union {verifiedId_220}
        ELSE inviteUsedBy))
    /\ roundProbeUsers' := roundProbeUsers
    /\ lastCrossTenantRejected' := lastCrossTenantRejected

(*
  @type: (() => Bool);
*)
init ==
  users = [ u_79 \in USERS |-> initUser(u_79) ]
    /\ inviteRemaining = 1
    /\ inviteUsedBy = {}
    /\ roundProbeUsers = {}
    /\ lastLoginMismatchRejected = FALSE
    /\ lastCrossTenantRejected = FALSE

(*
  @type: (() => Bool);
*)
inv_all_safety ==
  inv_identity_matches_verified_profile
    /\ inv_admin_only_privileged_ops
    /\ inv_kicked_user_zero_active_surface
    /\ inv_invite_atomic_consumption
    /\ inv_round_probe_admin_sessions_only

(*
  @type: (() => Bool);
*)
step ==
  (\E v \in USERS:
      \E c \in USERS:
        login_with_jwxt(v, v, TRUE)
          \/ login_with_jwxt(v, v, FALSE)
          \/ login_with_jwxt(v, c, TRUE)
          \/ open_sse(v)
          \/ create_job(v, c)
          \/ probe_global_round(v)
          \/ admin_kick(v, c))

(*
  @type: (() => Bool);
*)
q_init == init

(*
  @type: (() => Bool);
*)
q_step == step

================================================================================
