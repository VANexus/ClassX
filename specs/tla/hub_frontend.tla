----------------------------- MODULE hub_frontend -----------------------------

EXTENDS Integers, Sequences, FiniteSets, TLC, Apalache, Variants

VARIABLE
  (*
    @type: Int;
  *)
  clientRev

VARIABLE
  (*
    @type: Bool;
  *)
  staleTagPending

VARIABLE
  (*
    @type: Int;
  *)
  ticketCount

VARIABLE
  (*
    @type: Bool;
  *)
  modalOpen

VARIABLE
  (*
    @type: Bool;
  *)
  ticketLostOnModal

VARIABLE
  (*
    @type: Str;
  *)
  cookieState

VARIABLE
  (*
    @type: Bool;
  *)
  previewActive

VARIABLE
  (*
    @type: Bool;
  *)
  previewPollutedTicket

VARIABLE
  (*
    @type: Bool;
  *)
  importSubmitting

VARIABLE
  (*
    @type: Bool;
  *)
  importTokenValid

VARIABLE
  (*
    @type: Bool;
  *)
  doubleImportOccurred

VARIABLE
  (*
    @type: Str;
  *)
  route

VARIABLE
  (*
    @type: Bool;
  *)
  redirectLoopOccurred

VARIABLE
  (*
    @type: Int;
  *)
  serverRev

(*
  @type: ((Str) => Bool);
*)
navigate_protected(target_135) ==
  ((target_135 = "/courses" \/ target_135 = "/plan")
      \/ target_135 = "/admin/reputation")
    /\ route' := (IF cookieState = "none" THEN "/login" ELSE target_135)
    /\ redirectLoopOccurred' := redirectLoopOccurred
    /\ cookieState' := cookieState
    /\ serverRev' := serverRev
    /\ clientRev' := clientRev
    /\ staleTagPending' := staleTagPending
    /\ ticketCount' := ticketCount
    /\ modalOpen' := FALSE
    /\ ticketLostOnModal' := ticketLostOnModal
    /\ previewActive' := previewActive
    /\ previewPollutedTicket' := previewPollutedTicket
    /\ importSubmitting' := importSubmitting
    /\ importTokenValid' := importTokenValid
    /\ doubleImportOccurred' := doubleImportOccurred

(*
  @type: (() => Bool);
*)
login_success ==
  route = "/login"
    /\ cookieState' := "valid"
    /\ route' := "/courses"
    /\ redirectLoopOccurred' := redirectLoopOccurred
    /\ serverRev' := serverRev
    /\ clientRev' := clientRev
    /\ staleTagPending' := staleTagPending
    /\ ticketCount' := ticketCount
    /\ modalOpen' := modalOpen
    /\ ticketLostOnModal' := ticketLostOnModal
    /\ previewActive' := previewActive
    /\ previewPollutedTicket' := previewPollutedTicket
    /\ importSubmitting' := importSubmitting
    /\ importTokenValid' := importTokenValid
    /\ doubleImportOccurred' := doubleImportOccurred

(*
  @type: (() => Bool);
*)
expire_cookie ==
  cookieState = "valid"
    /\ cookieState' := "expired"
    /\ route' := "/login"
    /\ modalOpen' := FALSE
    /\ redirectLoopOccurred' := redirectLoopOccurred
    /\ serverRev' := serverRev
    /\ clientRev' := clientRev
    /\ staleTagPending' := staleTagPending
    /\ ticketCount' := ticketCount
    /\ ticketLostOnModal' := ticketLostOnModal
    /\ previewActive' := previewActive
    /\ previewPollutedTicket' := previewPollutedTicket
    /\ importSubmitting' := importSubmitting
    /\ importTokenValid' := importTokenValid
    /\ doubleImportOccurred' := doubleImportOccurred

(*
  @type: (() => Bool);
*)
server_action_mutate ==
  cookieState = "valid"
    /\ serverRev < 3
    /\ serverRev' := serverRev + 1
    /\ staleTagPending' := TRUE
    /\ clientRev' := clientRev
    /\ cookieState' := cookieState
    /\ route' := route
    /\ redirectLoopOccurred' := redirectLoopOccurred
    /\ ticketCount' := ticketCount
    /\ modalOpen' := modalOpen
    /\ ticketLostOnModal' := ticketLostOnModal
    /\ previewActive' := previewActive
    /\ previewPollutedTicket' := previewPollutedTicket
    /\ importSubmitting' := importSubmitting
    /\ importTokenValid' := importTokenValid
    /\ doubleImportOccurred' := doubleImportOccurred

(*
  @type: (() => Bool);
*)
update_tag_reconcile ==
  staleTagPending
    /\ clientRev' := serverRev
    /\ staleTagPending' := FALSE
    /\ cookieState' := cookieState
    /\ route' := route
    /\ redirectLoopOccurred' := redirectLoopOccurred
    /\ serverRev' := serverRev
    /\ ticketCount' := ticketCount
    /\ modalOpen' := modalOpen
    /\ ticketLostOnModal' := ticketLostOnModal
    /\ previewActive' := previewActive
    /\ previewPollutedTicket' := previewPollutedTicket
    /\ importSubmitting' := importSubmitting
    /\ importTokenValid' := importTokenValid
    /\ doubleImportOccurred' := doubleImportOccurred

(*
  @type: (() => Bool);
*)
add_course_to_ticket ==
  cookieState = "valid"
    /\ route = "/courses"
    /\ ticketCount < 3
    /\ ticketCount' := ticketCount + 1
    /\ cookieState' := cookieState
    /\ route' := route
    /\ redirectLoopOccurred' := redirectLoopOccurred
    /\ serverRev' := serverRev
    /\ clientRev' := clientRev
    /\ staleTagPending' := staleTagPending
    /\ modalOpen' := modalOpen
    /\ ticketLostOnModal' := ticketLostOnModal
    /\ previewActive' := previewActive
    /\ previewPollutedTicket' := previewPollutedTicket
    /\ importSubmitting' := importSubmitting
    /\ importTokenValid' := importTokenValid
    /\ doubleImportOccurred' := doubleImportOccurred

(*
  @type: (() => Bool);
*)
open_reputation_modal ==
  cookieState = "valid"
    /\ route = "/courses"
    /\ ~modalOpen
    /\ modalOpen' := TRUE
    /\ ticketCount' := ticketCount
    /\ ticketLostOnModal' := ticketLostOnModal
    /\ cookieState' := cookieState
    /\ route' := route
    /\ redirectLoopOccurred' := redirectLoopOccurred
    /\ serverRev' := serverRev
    /\ clientRev' := clientRev
    /\ staleTagPending' := staleTagPending
    /\ previewActive' := previewActive
    /\ previewPollutedTicket' := previewPollutedTicket
    /\ importSubmitting' := importSubmitting
    /\ importTokenValid' := importTokenValid
    /\ doubleImportOccurred' := doubleImportOccurred

(*
  @type: (() => Bool);
*)
close_reputation_modal ==
  modalOpen
    /\ modalOpen' := FALSE
    /\ ticketCount' := ticketCount
    /\ ticketLostOnModal' := ticketLostOnModal
    /\ cookieState' := cookieState
    /\ route' := route
    /\ redirectLoopOccurred' := redirectLoopOccurred
    /\ serverRev' := serverRev
    /\ clientRev' := clientRev
    /\ staleTagPending' := staleTagPending
    /\ previewActive' := previewActive
    /\ previewPollutedTicket' := previewPollutedTicket
    /\ importSubmitting' := importSubmitting
    /\ importTokenValid' := importTokenValid
    /\ doubleImportOccurred' := doubleImportOccurred

(*
  @type: (() => Bool);
*)
toggle_rec_preview ==
  cookieState = "valid"
    /\ route = "/courses"
    /\ previewActive' := (~previewActive)
    /\ ticketCount' := ticketCount
    /\ previewPollutedTicket' := previewPollutedTicket
    /\ cookieState' := cookieState
    /\ route' := route
    /\ redirectLoopOccurred' := redirectLoopOccurred
    /\ serverRev' := serverRev
    /\ clientRev' := clientRev
    /\ staleTagPending' := staleTagPending
    /\ modalOpen' := modalOpen
    /\ ticketLostOnModal' := ticketLostOnModal
    /\ importSubmitting' := importSubmitting
    /\ importTokenValid' := importTokenValid
    /\ doubleImportOccurred' := doubleImportOccurred

(*
  @type: (() => Bool);
*)
cms_preview_ready ==
  cookieState = "valid"
    /\ route = "/admin/reputation"
    /\ ~importSubmitting
    /\ importTokenValid' := TRUE
    /\ cookieState' := cookieState
    /\ route' := route
    /\ redirectLoopOccurred' := redirectLoopOccurred
    /\ serverRev' := serverRev
    /\ clientRev' := clientRev
    /\ staleTagPending' := staleTagPending
    /\ ticketCount' := ticketCount
    /\ modalOpen' := modalOpen
    /\ ticketLostOnModal' := ticketLostOnModal
    /\ previewActive' := previewActive
    /\ previewPollutedTicket' := previewPollutedTicket
    /\ importSubmitting' := importSubmitting
    /\ doubleImportOccurred' := doubleImportOccurred

(*
  @type: (() => Bool);
*)
cms_apply_import_start ==
  cookieState = "valid"
    /\ route = "/admin/reputation"
    /\ importTokenValid
    /\ ~importSubmitting
    /\ importSubmitting' := TRUE
    /\ importTokenValid' := FALSE
    /\ doubleImportOccurred' := doubleImportOccurred
    /\ cookieState' := cookieState
    /\ route' := route
    /\ redirectLoopOccurred' := redirectLoopOccurred
    /\ serverRev' := serverRev
    /\ clientRev' := clientRev
    /\ staleTagPending' := staleTagPending
    /\ ticketCount' := ticketCount
    /\ modalOpen' := modalOpen
    /\ ticketLostOnModal' := ticketLostOnModal
    /\ previewActive' := previewActive
    /\ previewPollutedTicket' := previewPollutedTicket

(*
  @type: (() => Bool);
*)
cms_apply_import_finish ==
  importSubmitting
    /\ importSubmitting' := FALSE
    /\ cookieState' := cookieState
    /\ route' := route
    /\ redirectLoopOccurred' := redirectLoopOccurred
    /\ serverRev' := serverRev
    /\ clientRev' := clientRev
    /\ staleTagPending' := staleTagPending
    /\ ticketCount' := ticketCount
    /\ modalOpen' := modalOpen
    /\ ticketLostOnModal' := ticketLostOnModal
    /\ previewActive' := previewActive
    /\ previewPollutedTicket' := previewPollutedTicket
    /\ importTokenValid' := importTokenValid
    /\ doubleImportOccurred' := doubleImportOccurred

(*
  @type: (() => Bool);
*)
init ==
  cookieState = "none"
    /\ route = "/login"
    /\ redirectLoopOccurred = FALSE
    /\ serverRev = 0
    /\ clientRev = 0
    /\ staleTagPending = FALSE
    /\ ticketCount = 0
    /\ modalOpen = FALSE
    /\ ticketLostOnModal = FALSE
    /\ previewActive = FALSE
    /\ previewPollutedTicket = FALSE
    /\ importSubmitting = FALSE
    /\ importTokenValid = FALSE
    /\ doubleImportOccurred = FALSE

(*
  @type: (() => Bool);
*)
inv_all_safety ==
  ~redirectLoopOccurred
    /\ ~ticketLostOnModal
    /\ ~previewPollutedTicket
    /\ ~doubleImportOccurred
    /\ clientRev <= serverRev
    /\ ~(importSubmitting /\ importTokenValid)
    /\ (IF route = "/login" THEN ~modalOpen ELSE TRUE)

(*
  @type: (() => Bool);
*)
step ==
  navigate_protected("/courses")
    \/ navigate_protected("/plan")
    \/ navigate_protected("/admin/reputation")
    \/ login_success
    \/ expire_cookie
    \/ server_action_mutate
    \/ update_tag_reconcile
    \/ add_course_to_ticket
    \/ open_reputation_modal
    \/ close_reputation_modal
    \/ toggle_rec_preview
    \/ cms_preview_ready
    \/ cms_apply_import_start
    \/ cms_apply_import_finish

(*
  @type: (() => Bool);
*)
q_init == init

(*
  @type: (() => Bool);
*)
q_step == step

================================================================================
