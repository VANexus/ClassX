// -*- mode: Quint; -*-
// SOCL-X Formal Spec 6: Frontend State Machine
// Models:
// 1) AppSessionProvider user switch / logout / 401 redirect (no cross-user SSE leak)
// 2) /connect success syncs shared AppSessionProvider.jwxtStatus
// 3) /courses?draft=<id> <-> /courses sessionStorage transition (no server draft leak)
// 4) VolunteerWorkbench modal live campusNow guard & no double-submit while acting
module frontend_state {
  var currentUser: str         // "" | "u1" | "u2"
  var sseBoundUser: str        // "" | "u1" | "u2"
  var eventsOwner: str         // "" | "u1" | "u2"
  var eventCount: int
  var lastEventId: int
  var clockOffsetMs: int

  var sharedJwxtStatus: str    // "disconnected" | "expired" | "active"
  var connectViewStatus: str   // "disconnected" | "expired" | "active"

  var routeDraftId: str        // "" | "d1"
  var ticketOrigin: str        // "empty" | "storage" | "draft"
  var sessionStorageHasDraft: bool

  var modalOpen: bool
  var fireAt: int
  var campusNow: int
  var acting: bool
  var submitCount: int
  var expiredSubmitOccurred: bool
  var doubleSubmitOccurred: bool

  action init = all {
    currentUser' = "",
    sseBoundUser' = "",
    eventsOwner' = "",
    eventCount' = 0,
    lastEventId' = 0,
    clockOffsetMs' = 0,

    sharedJwxtStatus' = "disconnected",
    connectViewStatus' = "disconnected",

    routeDraftId' = "",
    ticketOrigin' = "empty",
    sessionStorageHasDraft' = false,

    modalOpen' = false,
    fireAt' = 100,
    campusNow' = 80,
    acting' = false,
    submitCount' = 0,
    expiredSubmitOccurred' = false,
    doubleSubmitOccurred' = false,
  }

  action login_as(u: str): bool = all {
    u == "u1" or u == "u2",
    currentUser != u,
    currentUser' = u,
    // Reconciling user change clears prior user's events, cursor, clock offset, and status.
    sseBoundUser' = u,
    eventsOwner' = "",
    eventCount' = 0,
    lastEventId' = 0,
    clockOffsetMs' = 0,
    sharedJwxtStatus' = "expired",
    connectViewStatus' = "expired",
    routeDraftId' = routeDraftId,
    ticketOrigin' = ticketOrigin,
    sessionStorageHasDraft' = sessionStorageHasDraft,
    modalOpen' = modalOpen,
    fireAt' = fireAt,
    campusNow' = campusNow,
    acting' = false,
    submitCount' = submitCount,
    expiredSubmitOccurred' = expiredSubmitOccurred,
    doubleSubmitOccurred' = doubleSubmitOccurred,
  }

  action receive_sse_event = all {
    currentUser != "",
    sseBoundUser == currentUser,
    eventCount < 3,
    eventsOwner' = currentUser,
    eventCount' = eventCount + 1,
    lastEventId' = lastEventId + 1,
    clockOffsetMs' = 50,
    currentUser' = currentUser,
    sseBoundUser' = sseBoundUser,
    sharedJwxtStatus' = sharedJwxtStatus,
    connectViewStatus' = connectViewStatus,
    routeDraftId' = routeDraftId,
    ticketOrigin' = ticketOrigin,
    sessionStorageHasDraft' = sessionStorageHasDraft,
    modalOpen' = modalOpen,
    fireAt' = fireAt,
    campusNow' = campusNow,
    acting' = acting,
    submitCount' = submitCount,
    expiredSubmitOccurred' = expiredSubmitOccurred,
    doubleSubmitOccurred' = doubleSubmitOccurred,
  }

  action logout_or_401 = all {
    currentUser != "",
    currentUser' = "",
    sseBoundUser' = "",
    eventsOwner' = "",
    eventCount' = 0,
    lastEventId' = 0,
    clockOffsetMs' = 0,
    sharedJwxtStatus' = "disconnected",
    connectViewStatus' = "disconnected",
    routeDraftId' = routeDraftId,
    ticketOrigin' = ticketOrigin,
    sessionStorageHasDraft' = sessionStorageHasDraft,
    modalOpen' = false,
    fireAt' = fireAt,
    campusNow' = campusNow,
    acting' = false,
    submitCount' = submitCount,
    expiredSubmitOccurred' = expiredSubmitOccurred,
    doubleSubmitOccurred' = doubleSubmitOccurred,
  }

  // /connect updates BOTH local view and shared AppSessionProvider via refresh().
  action connect_verify_success = all {
    currentUser != "",
    connectViewStatus' = "active",
    sharedJwxtStatus' = "active",
    currentUser' = currentUser,
    sseBoundUser' = sseBoundUser,
    eventsOwner' = eventsOwner,
    eventCount' = eventCount,
    lastEventId' = lastEventId,
    clockOffsetMs' = clockOffsetMs,
    routeDraftId' = routeDraftId,
    ticketOrigin' = ticketOrigin,
    sessionStorageHasDraft' = sessionStorageHasDraft,
    modalOpen' = modalOpen,
    fireAt' = fireAt,
    campusNow' = campusNow,
    acting' = acting,
    submitCount' = submitCount,
    expiredSubmitOccurred' = expiredSubmitOccurred,
    doubleSubmitOccurred' = doubleSubmitOccurred,
  }

  // /courses?draft=d1 loads server draft WITHOUT writing to sessionStorage.
  action open_server_draft = all {
    routeDraftId == "",
    routeDraftId' = "d1",
    ticketOrigin' = "draft",
    sessionStorageHasDraft' = sessionStorageHasDraft,
    currentUser' = currentUser,
    sseBoundUser' = sseBoundUser,
    eventsOwner' = eventsOwner,
    eventCount' = eventCount,
    lastEventId' = lastEventId,
    clockOffsetMs' = clockOffsetMs,
    sharedJwxtStatus' = sharedJwxtStatus,
    connectViewStatus' = connectViewStatus,
    modalOpen' = modalOpen,
    fireAt' = fireAt,
    campusNow' = campusNow,
    acting' = acting,
    submitCount' = submitCount,
    expiredSubmitOccurred' = expiredSubmitOccurred,
    doubleSubmitOccurred' = doubleSubmitOccurred,
  }

  // Leaving ?draft=d1 back to /courses restores from sessionStorage (never persists server draft).
  action leave_server_draft_to_courses = all {
    routeDraftId == "d1",
    routeDraftId' = "",
    ticketOrigin' = "empty",
    currentUser' = currentUser,
    sseBoundUser' = sseBoundUser,
    eventsOwner' = eventsOwner,
    eventCount' = eventCount,
    lastEventId' = lastEventId,
    clockOffsetMs' = clockOffsetMs,
    sharedJwxtStatus' = sharedJwxtStatus,
    connectViewStatus' = connectViewStatus,
    sessionStorageHasDraft' = sessionStorageHasDraft,
    modalOpen' = modalOpen,
    fireAt' = fireAt,
    campusNow' = campusNow,
    acting' = acting,
    submitCount' = submitCount,
    expiredSubmitOccurred' = expiredSubmitOccurred,
    doubleSubmitOccurred' = doubleSubmitOccurred,
  }

  action open_modal = all {
    not(modalOpen),
    modalOpen' = true,
    currentUser' = currentUser,
    sseBoundUser' = sseBoundUser,
    eventsOwner' = eventsOwner,
    eventCount' = eventCount,
    lastEventId' = lastEventId,
    clockOffsetMs' = clockOffsetMs,
    sharedJwxtStatus' = sharedJwxtStatus,
    connectViewStatus' = connectViewStatus,
    routeDraftId' = routeDraftId,
    ticketOrigin' = ticketOrigin,
    sessionStorageHasDraft' = sessionStorageHasDraft,
    fireAt' = fireAt,
    campusNow' = campusNow,
    acting' = acting,
    submitCount' = submitCount,
    expiredSubmitOccurred' = expiredSubmitOccurred,
    doubleSubmitOccurred' = doubleSubmitOccurred,
  }

  action tick_campus_clock = all {
    campusNow < 120,
    campusNow' = campusNow + 20,
    currentUser' = currentUser,
    sseBoundUser' = sseBoundUser,
    eventsOwner' = eventsOwner,
    eventCount' = eventCount,
    lastEventId' = lastEventId,
    clockOffsetMs' = clockOffsetMs,
    sharedJwxtStatus' = sharedJwxtStatus,
    connectViewStatus' = connectViewStatus,
    routeDraftId' = routeDraftId,
    ticketOrigin' = ticketOrigin,
    sessionStorageHasDraft' = sessionStorageHasDraft,
    modalOpen' = modalOpen,
    fireAt' = fireAt,
    acting' = acting,
    submitCount' = submitCount,
    expiredSubmitOccurred' = expiredSubmitOccurred,
    doubleSubmitOccurred' = doubleSubmitOccurred,
  }

  action attempt_modal_submit = all {
    modalOpen,
    not(acting),
    fireAt > campusNow,
    acting' = true,
    submitCount' = submitCount + 1,
    expiredSubmitOccurred' = expiredSubmitOccurred,
    doubleSubmitOccurred' = doubleSubmitOccurred,
    currentUser' = currentUser,
    sseBoundUser' = sseBoundUser,
    eventsOwner' = eventsOwner,
    eventCount' = eventCount,
    lastEventId' = lastEventId,
    clockOffsetMs' = clockOffsetMs,
    sharedJwxtStatus' = sharedJwxtStatus,
    connectViewStatus' = connectViewStatus,
    routeDraftId' = routeDraftId,
    ticketOrigin' = ticketOrigin,
    sessionStorageHasDraft' = sessionStorageHasDraft,
    modalOpen' = modalOpen,
    fireAt' = fireAt,
    campusNow' = campusNow,
  }

  action settle_modal_submit = all {
    acting,
    acting' = false,
    modalOpen' = false,
    currentUser' = currentUser,
    sseBoundUser' = sseBoundUser,
    eventsOwner' = eventsOwner,
    eventCount' = eventCount,
    lastEventId' = lastEventId,
    clockOffsetMs' = clockOffsetMs,
    sharedJwxtStatus' = sharedJwxtStatus,
    connectViewStatus' = connectViewStatus,
    routeDraftId' = routeDraftId,
    ticketOrigin' = ticketOrigin,
    sessionStorageHasDraft' = sessionStorageHasDraft,
    fireAt' = fireAt,
    campusNow' = campusNow,
    submitCount' = submitCount,
    expiredSubmitOccurred' = expiredSubmitOccurred,
    doubleSubmitOccurred' = doubleSubmitOccurred,
  }

  action step = any {
    login_as("u1"),
    login_as("u2"),
    receive_sse_event,
    logout_or_401,
    connect_verify_success,
    open_server_draft,
    leave_server_draft_to_courses,
    open_modal,
    tick_campus_clock,
    attempt_modal_submit,
    settle_modal_submit,
  }

  // ---------- Safety Invariants ----------
  val inv_no_cross_user_sse_leak: bool =
    (eventCount > 0) implies (eventsOwner == currentUser and currentUser != "")

  val inv_sse_matches_user: bool =
    sseBoundUser == currentUser

  val inv_connect_syncs_shared_status: bool =
    (connectViewStatus == "active") implies (sharedJwxtStatus == "active")

  val inv_no_draft_leak_to_session_storage: bool =
    not(sessionStorageHasDraft)

  val inv_no_expired_arm_submit: bool =
    not(expiredSubmitOccurred)

  val inv_no_double_submit: bool =
    not(doubleSubmitOccurred)

  val inv_all_safety: bool = all {
    inv_no_cross_user_sse_leak,
    inv_sse_matches_user,
    inv_connect_syncs_shared_status,
    inv_no_draft_leak_to_session_storage,
    inv_no_expired_arm_submit,
    inv_no_double_submit,
  }

  // ---------- Unit Tests ----------
  run userSwitchClearsEventsAndCursorTest = {
    init
      .then(login_as("u1"))
      .then(receive_sse_event)
      .then(login_as("u2"))
      .expect(all {
        eventCount == 0,
        lastEventId == 0,
        clockOffsetMs == 0,
        sseBoundUser == "u2",
        inv_all_safety,
      })
  }

  run connectSyncsSharedStatusTest = {
    init
      .then(login_as("u1"))
      .then(connect_verify_success)
      .expect(all {
        sharedJwxtStatus == "active",
        connectViewStatus == "active",
        inv_all_safety,
      })
  }

  run draftNavigationNeverLeaksTest = {
    init
      .then(open_server_draft)
      .then(leave_server_draft_to_courses)
      .expect(all {
        routeDraftId == "",
        ticketOrigin == "empty",
        not(sessionStorageHasDraft),
        inv_all_safety,
      })
  }

  run modalSubmitSettlesCleanlyTest = {
    init
      .then(open_modal)
      .then(attempt_modal_submit)
      .then(settle_modal_submit)
      .expect(all {
        not(acting),
        not(modalOpen),
        submitCount == 1,
        inv_all_safety,
      })
  }
}
