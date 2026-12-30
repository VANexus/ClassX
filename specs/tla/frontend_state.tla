---------------------------- MODULE frontend_state ----------------------------

EXTENDS Integers, Sequences, FiniteSets, TLC, Apalache, Variants

VARIABLE
  (*
    @type: Int;
  *)
  lastEventId

VARIABLE
  (*
    @type: Int;
  *)
  clockOffsetMs

VARIABLE
  (*
    @type: Str;
  *)
  sharedJwxtStatus

VARIABLE
  (*
    @type: Str;
  *)
  connectViewStatus

VARIABLE
  (*
    @type: Str;
  *)
  routeDraftId

VARIABLE
  (*
    @type: Str;
  *)
  currentUser

VARIABLE
  (*
    @type: Str;
  *)
  ticketOrigin

VARIABLE
  (*
    @type: Bool;
  *)
  sessionStorageHasDraft

VARIABLE
  (*
    @type: Bool;
  *)
  modalOpen

VARIABLE
  (*
    @type: Int;
  *)
  fireAt

VARIABLE
  (*
    @type: Int;
  *)
  campusNow

VARIABLE
  (*
    @type: Bool;
  *)
  acting

VARIABLE
  (*
    @type: Int;
  *)
  submitCount

VARIABLE
  (*
    @type: Bool;
  *)
  expiredSubmitOccurred

VARIABLE
  (*
    @type: Bool;
  *)
  doubleSubmitOccurred

VARIABLE
  (*
    @type: Str;
  *)
  sseBoundUser

VARIABLE
  (*
    @type: Str;
  *)
  eventsOwner

VARIABLE
  (*
    @type: Int;
  *)
  eventCount

(*
  @type: ((Str) => Bool);
*)
login_as(u_161) ==
  (u_161 = "u1" \/ u_161 = "u2")
    /\ currentUser /= u_161
    /\ currentUser' := u_161
    /\ sseBoundUser' := u_161
    /\ eventsOwner' := ""
    /\ eventCount' := 0
    /\ lastEventId' := 0
    /\ clockOffsetMs' := 0
    /\ sharedJwxtStatus' := "expired"
    /\ connectViewStatus' := "expired"
    /\ routeDraftId' := routeDraftId
    /\ ticketOrigin' := ticketOrigin
    /\ sessionStorageHasDraft' := sessionStorageHasDraft
    /\ modalOpen' := modalOpen
    /\ fireAt' := fireAt
    /\ campusNow' := campusNow
    /\ acting' := FALSE
    /\ submitCount' := submitCount
    /\ expiredSubmitOccurred' := expiredSubmitOccurred
    /\ doubleSubmitOccurred' := doubleSubmitOccurred

(*
  @type: (() => Bool);
*)
receive_sse_event ==
  currentUser /= ""
    /\ sseBoundUser = currentUser
    /\ eventCount < 3
    /\ eventsOwner' := currentUser
    /\ eventCount' := eventCount + 1
    /\ lastEventId' := lastEventId + 1
    /\ clockOffsetMs' := 50
    /\ currentUser' := currentUser
    /\ sseBoundUser' := sseBoundUser
    /\ sharedJwxtStatus' := sharedJwxtStatus
    /\ connectViewStatus' := connectViewStatus
    /\ routeDraftId' := routeDraftId
    /\ ticketOrigin' := ticketOrigin
    /\ sessionStorageHasDraft' := sessionStorageHasDraft
    /\ modalOpen' := modalOpen
    /\ fireAt' := fireAt
    /\ campusNow' := campusNow
    /\ acting' := acting
    /\ submitCount' := submitCount
    /\ expiredSubmitOccurred' := expiredSubmitOccurred
    /\ doubleSubmitOccurred' := doubleSubmitOccurred

(*
  @type: (() => Bool);
*)
logout_or_401 ==
  currentUser /= ""
    /\ currentUser' := ""
    /\ sseBoundUser' := ""
    /\ eventsOwner' := ""
    /\ eventCount' := 0
    /\ lastEventId' := 0
    /\ clockOffsetMs' := 0
    /\ sharedJwxtStatus' := "disconnected"
    /\ connectViewStatus' := "disconnected"
    /\ routeDraftId' := routeDraftId
    /\ ticketOrigin' := ticketOrigin
    /\ sessionStorageHasDraft' := sessionStorageHasDraft
    /\ modalOpen' := FALSE
    /\ fireAt' := fireAt
    /\ campusNow' := campusNow
    /\ acting' := FALSE
    /\ submitCount' := submitCount
    /\ expiredSubmitOccurred' := expiredSubmitOccurred
    /\ doubleSubmitOccurred' := doubleSubmitOccurred

(*
  @type: (() => Bool);
*)
connect_verify_success ==
  currentUser /= ""
    /\ connectViewStatus' := "active"
    /\ sharedJwxtStatus' := "active"
    /\ currentUser' := currentUser
    /\ sseBoundUser' := sseBoundUser
    /\ eventsOwner' := eventsOwner
    /\ eventCount' := eventCount
    /\ lastEventId' := lastEventId
    /\ clockOffsetMs' := clockOffsetMs
    /\ routeDraftId' := routeDraftId
    /\ ticketOrigin' := ticketOrigin
    /\ sessionStorageHasDraft' := sessionStorageHasDraft
    /\ modalOpen' := modalOpen
    /\ fireAt' := fireAt
    /\ campusNow' := campusNow
    /\ acting' := acting
    /\ submitCount' := submitCount
    /\ expiredSubmitOccurred' := expiredSubmitOccurred
    /\ doubleSubmitOccurred' := doubleSubmitOccurred

(*
  @type: (() => Bool);
*)
open_server_draft ==
  routeDraftId = ""
    /\ routeDraftId' := "d1"
    /\ ticketOrigin' := "draft"
    /\ sessionStorageHasDraft' := sessionStorageHasDraft
    /\ currentUser' := currentUser
    /\ sseBoundUser' := sseBoundUser
    /\ eventsOwner' := eventsOwner
    /\ eventCount' := eventCount
    /\ lastEventId' := lastEventId
    /\ clockOffsetMs' := clockOffsetMs
    /\ sharedJwxtStatus' := sharedJwxtStatus
    /\ connectViewStatus' := connectViewStatus
    /\ modalOpen' := modalOpen
    /\ fireAt' := fireAt
    /\ campusNow' := campusNow
    /\ acting' := acting
    /\ submitCount' := submitCount
    /\ expiredSubmitOccurred' := expiredSubmitOccurred
    /\ doubleSubmitOccurred' := doubleSubmitOccurred

(*
  @type: (() => Bool);
*)
leave_server_draft_to_courses ==
  routeDraftId = "d1"
    /\ routeDraftId' := ""
    /\ ticketOrigin' := "empty"
    /\ currentUser' := currentUser
    /\ sseBoundUser' := sseBoundUser
    /\ eventsOwner' := eventsOwner
    /\ eventCount' := eventCount
    /\ lastEventId' := lastEventId
    /\ clockOffsetMs' := clockOffsetMs
    /\ sharedJwxtStatus' := sharedJwxtStatus
    /\ connectViewStatus' := connectViewStatus
    /\ sessionStorageHasDraft' := sessionStorageHasDraft
    /\ modalOpen' := modalOpen
    /\ fireAt' := fireAt
    /\ campusNow' := campusNow
    /\ acting' := acting
    /\ submitCount' := submitCount
    /\ expiredSubmitOccurred' := expiredSubmitOccurred
    /\ doubleSubmitOccurred' := doubleSubmitOccurred

(*
  @type: (() => Bool);
*)
open_modal ==
  ~modalOpen
    /\ modalOpen' := TRUE
    /\ currentUser' := currentUser
    /\ sseBoundUser' := sseBoundUser
    /\ eventsOwner' := eventsOwner
    /\ eventCount' := eventCount
    /\ lastEventId' := lastEventId
    /\ clockOffsetMs' := clockOffsetMs
    /\ sharedJwxtStatus' := sharedJwxtStatus
    /\ connectViewStatus' := connectViewStatus
    /\ routeDraftId' := routeDraftId
    /\ ticketOrigin' := ticketOrigin
    /\ sessionStorageHasDraft' := sessionStorageHasDraft
    /\ fireAt' := fireAt
    /\ campusNow' := campusNow
    /\ acting' := acting
    /\ submitCount' := submitCount
    /\ expiredSubmitOccurred' := expiredSubmitOccurred
    /\ doubleSubmitOccurred' := doubleSubmitOccurred

(*
  @type: (() => Bool);
*)
tick_campus_clock ==
  campusNow < 120
    /\ campusNow' := campusNow + 20
    /\ currentUser' := currentUser
    /\ sseBoundUser' := sseBoundUser
    /\ eventsOwner' := eventsOwner
    /\ eventCount' := eventCount
    /\ lastEventId' := lastEventId
    /\ clockOffsetMs' := clockOffsetMs
    /\ sharedJwxtStatus' := sharedJwxtStatus
    /\ connectViewStatus' := connectViewStatus
    /\ routeDraftId' := routeDraftId
    /\ ticketOrigin' := ticketOrigin
    /\ sessionStorageHasDraft' := sessionStorageHasDraft
    /\ modalOpen' := modalOpen
    /\ fireAt' := fireAt
    /\ acting' := acting
    /\ submitCount' := submitCount
    /\ expiredSubmitOccurred' := expiredSubmitOccurred
    /\ doubleSubmitOccurred' := doubleSubmitOccurred

(*
  @type: (() => Bool);
*)
attempt_modal_submit ==
  modalOpen
    /\ ~acting
    /\ fireAt > campusNow
    /\ acting' := TRUE
    /\ submitCount' := submitCount + 1
    /\ expiredSubmitOccurred' := expiredSubmitOccurred
    /\ doubleSubmitOccurred' := doubleSubmitOccurred
    /\ currentUser' := currentUser
    /\ sseBoundUser' := sseBoundUser
    /\ eventsOwner' := eventsOwner
    /\ eventCount' := eventCount
    /\ lastEventId' := lastEventId
    /\ clockOffsetMs' := clockOffsetMs
    /\ sharedJwxtStatus' := sharedJwxtStatus
    /\ connectViewStatus' := connectViewStatus
    /\ routeDraftId' := routeDraftId
    /\ ticketOrigin' := ticketOrigin
    /\ sessionStorageHasDraft' := sessionStorageHasDraft
    /\ modalOpen' := modalOpen
    /\ fireAt' := fireAt
    /\ campusNow' := campusNow

(*
  @type: (() => Bool);
*)
settle_modal_submit ==
  acting
    /\ acting' := FALSE
    /\ modalOpen' := FALSE
    /\ currentUser' := currentUser
    /\ sseBoundUser' := sseBoundUser
    /\ eventsOwner' := eventsOwner
    /\ eventCount' := eventCount
    /\ lastEventId' := lastEventId
    /\ clockOffsetMs' := clockOffsetMs
    /\ sharedJwxtStatus' := sharedJwxtStatus
    /\ connectViewStatus' := connectViewStatus
    /\ routeDraftId' := routeDraftId
    /\ ticketOrigin' := ticketOrigin
    /\ sessionStorageHasDraft' := sessionStorageHasDraft
    /\ fireAt' := fireAt
    /\ campusNow' := campusNow
    /\ submitCount' := submitCount
    /\ expiredSubmitOccurred' := expiredSubmitOccurred
    /\ doubleSubmitOccurred' := doubleSubmitOccurred

(*
  @type: (() => Bool);
*)
inv_no_cross_user_sse_leak ==
  eventCount > 0 => eventsOwner = currentUser /\ currentUser /= ""

(*
  @type: (() => Bool);
*)
inv_sse_matches_user == sseBoundUser = currentUser

(*
  @type: (() => Bool);
*)
inv_connect_syncs_shared_status ==
  connectViewStatus = "active" => sharedJwxtStatus = "active"

(*
  @type: (() => Bool);
*)
inv_no_draft_leak_to_session_storage == ~sessionStorageHasDraft

(*
  @type: (() => Bool);
*)
inv_no_expired_arm_submit == ~expiredSubmitOccurred

(*
  @type: (() => Bool);
*)
inv_no_double_submit == ~doubleSubmitOccurred

(*
  @type: (() => Bool);
*)
init ==
  currentUser = ""
    /\ sseBoundUser = ""
    /\ eventsOwner = ""
    /\ eventCount = 0
    /\ lastEventId = 0
    /\ clockOffsetMs = 0
    /\ sharedJwxtStatus = "disconnected"
    /\ connectViewStatus = "disconnected"
    /\ routeDraftId = ""
    /\ ticketOrigin = "empty"
    /\ sessionStorageHasDraft = FALSE
    /\ modalOpen = FALSE
    /\ fireAt = 100
    /\ campusNow = 80
    /\ acting = FALSE
    /\ submitCount = 0
    /\ expiredSubmitOccurred = FALSE
    /\ doubleSubmitOccurred = FALSE

(*
  @type: (() => Bool);
*)
step ==
  login_as("u1")
    \/ login_as("u2")
    \/ receive_sse_event
    \/ logout_or_401
    \/ connect_verify_success
    \/ open_server_draft
    \/ leave_server_draft_to_courses
    \/ open_modal
    \/ tick_campus_clock
    \/ attempt_modal_submit
    \/ settle_modal_submit

(*
  @type: (() => Bool);
*)
inv_all_safety ==
  inv_no_cross_user_sse_leak
    /\ inv_sse_matches_user
    /\ inv_connect_syncs_shared_status
    /\ inv_no_draft_leak_to_session_storage
    /\ inv_no_expired_arm_submit
    /\ inv_no_double_submit

(*
  @type: (() => Bool);
*)
q_init == init

(*
  @type: (() => Bool);
*)
q_step == step

================================================================================
