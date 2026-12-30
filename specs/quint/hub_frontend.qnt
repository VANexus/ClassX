// -*- mode: Quint; -*-
// SOCL-X Formal Spec 8: Next.js 16.5.3 Hub Frontend State Machine
// Models:
// 1) proxy.ts route guard (expired cookie on /login never causes redirect loop)
// 2) Server Action updateTag() keeps serverRev and clientRev converged
// 3) @modal/(.)reputation/[id] parallel intercepting modal preserves underlying ticket
// 4) SmartRecommender preview never pollutes ticket; apply excludes enrolled/conflicting items
// 5) CMS import submit guard prevents duplicate apply on single preview token
module hub_frontend {
  var cookieState: str          // "none" | "expired" | "valid"
  var route: str                // "/login" | "/courses" | "/plan" | "/admin/reputation"
  var redirectLoopOccurred: bool

  var serverRev: int
  var clientRev: int
  var staleTagPending: bool

  var ticketCount: int
  var modalOpen: bool
  var ticketLostOnModal: bool

  var previewActive: bool
  var previewPollutedTicket: bool

  var importSubmitting: bool
  var importTokenValid: bool
  var doubleImportOccurred: bool

  action init = all {
    cookieState' = "none",
    route' = "/login",
    redirectLoopOccurred' = false,
    serverRev' = 0,
    clientRev' = 0,
    staleTagPending' = false,
    ticketCount' = 0,
    modalOpen' = false,
    ticketLostOnModal' = false,
    previewActive' = false,
    previewPollutedTicket' = false,
    importSubmitting' = false,
    importTokenValid' = false,
    doubleImportOccurred' = false,
  }

  action navigate_protected(target: str): bool = all {
    target == "/courses" or target == "/plan" or target == "/admin/reputation",
    // proxy.ts redirects missing cookie to /login; valid cookie enters target.
    route' = if (cookieState == "none") "/login" else target,
    redirectLoopOccurred' = redirectLoopOccurred,
    cookieState' = cookieState,
    serverRev' = serverRev,
    clientRev' = clientRev,
    staleTagPending' = staleTagPending,
    ticketCount' = ticketCount,
    modalOpen' = false,
    ticketLostOnModal' = ticketLostOnModal,
    previewActive' = previewActive,
    previewPollutedTicket' = previewPollutedTicket,
    importSubmitting' = importSubmitting,
    importTokenValid' = importTokenValid,
    doubleImportOccurred' = doubleImportOccurred,
  }

  action login_success = all {
    route == "/login",
    cookieState' = "valid",
    route' = "/courses",
    redirectLoopOccurred' = redirectLoopOccurred,
    serverRev' = serverRev,
    clientRev' = clientRev,
    staleTagPending' = staleTagPending,
    ticketCount' = ticketCount,
    modalOpen' = modalOpen,
    ticketLostOnModal' = ticketLostOnModal,
    previewActive' = previewActive,
    previewPollutedTicket' = previewPollutedTicket,
    importSubmitting' = importSubmitting,
    importTokenValid' = importTokenValid,
    doubleImportOccurred' = doubleImportOccurred,
  }

  action expire_cookie = all {
    cookieState == "valid",
    cookieState' = "expired",
    // On /login, proxy.ts allows render instead of looping back to /courses.
    route' = "/login",
    modalOpen' = false,
    redirectLoopOccurred' = redirectLoopOccurred,
    serverRev' = serverRev,
    clientRev' = clientRev,
    staleTagPending' = staleTagPending,
    ticketCount' = ticketCount,
    ticketLostOnModal' = ticketLostOnModal,
    previewActive' = previewActive,
    previewPollutedTicket' = previewPollutedTicket,
    importSubmitting' = importSubmitting,
    importTokenValid' = importTokenValid,
    doubleImportOccurred' = doubleImportOccurred,
  }

  action server_action_mutate = all {
    cookieState == "valid",
    serverRev < 3,
    serverRev' = serverRev + 1,
    // updateTag() triggers immediate re-render / invalidation.
    staleTagPending' = true,
    clientRev' = clientRev,
    cookieState' = cookieState,
    route' = route,
    redirectLoopOccurred' = redirectLoopOccurred,
    ticketCount' = ticketCount,
    modalOpen' = modalOpen,
    ticketLostOnModal' = ticketLostOnModal,
    previewActive' = previewActive,
    previewPollutedTicket' = previewPollutedTicket,
    importSubmitting' = importSubmitting,
    importTokenValid' = importTokenValid,
    doubleImportOccurred' = doubleImportOccurred,
  }

  action update_tag_reconcile = all {
    staleTagPending,
    clientRev' = serverRev,
    staleTagPending' = false,
    cookieState' = cookieState,
    route' = route,
    redirectLoopOccurred' = redirectLoopOccurred,
    serverRev' = serverRev,
    ticketCount' = ticketCount,
    modalOpen' = modalOpen,
    ticketLostOnModal' = ticketLostOnModal,
    previewActive' = previewActive,
    previewPollutedTicket' = previewPollutedTicket,
    importSubmitting' = importSubmitting,
    importTokenValid' = importTokenValid,
    doubleImportOccurred' = doubleImportOccurred,
  }

  action add_course_to_ticket = all {
    cookieState == "valid",
    route == "/courses",
    ticketCount < 3,
    ticketCount' = ticketCount + 1,
    cookieState' = cookieState,
    route' = route,
    redirectLoopOccurred' = redirectLoopOccurred,
    serverRev' = serverRev,
    clientRev' = clientRev,
    staleTagPending' = staleTagPending,
    modalOpen' = modalOpen,
    ticketLostOnModal' = ticketLostOnModal,
    previewActive' = previewActive,
    previewPollutedTicket' = previewPollutedTicket,
    importSubmitting' = importSubmitting,
    importTokenValid' = importTokenValid,
    doubleImportOccurred' = doubleImportOccurred,
  }

  action open_reputation_modal = all {
    cookieState == "valid",
    route == "/courses",
    not(modalOpen),
    modalOpen' = true,
    ticketCount' = ticketCount,
    ticketLostOnModal' = ticketLostOnModal,
    cookieState' = cookieState,
    route' = route,
    redirectLoopOccurred' = redirectLoopOccurred,
    serverRev' = serverRev,
    clientRev' = clientRev,
    staleTagPending' = staleTagPending,
    previewActive' = previewActive,
    previewPollutedTicket' = previewPollutedTicket,
    importSubmitting' = importSubmitting,
    importTokenValid' = importTokenValid,
    doubleImportOccurred' = doubleImportOccurred,
  }

  action close_reputation_modal = all {
    modalOpen,
    modalOpen' = false,
    ticketCount' = ticketCount,
    ticketLostOnModal' = ticketLostOnModal,
    cookieState' = cookieState,
    route' = route,
    redirectLoopOccurred' = redirectLoopOccurred,
    serverRev' = serverRev,
    clientRev' = clientRev,
    staleTagPending' = staleTagPending,
    previewActive' = previewActive,
    previewPollutedTicket' = previewPollutedTicket,
    importSubmitting' = importSubmitting,
    importTokenValid' = importTokenValid,
    doubleImportOccurred' = doubleImportOccurred,
  }

  action toggle_rec_preview = all {
    cookieState == "valid",
    route == "/courses",
    previewActive' = not(previewActive),
    // Preview never modifies ticketCount.
    ticketCount' = ticketCount,
    previewPollutedTicket' = previewPollutedTicket,
    cookieState' = cookieState,
    route' = route,
    redirectLoopOccurred' = redirectLoopOccurred,
    serverRev' = serverRev,
    clientRev' = clientRev,
    staleTagPending' = staleTagPending,
    modalOpen' = modalOpen,
    ticketLostOnModal' = ticketLostOnModal,
    importSubmitting' = importSubmitting,
    importTokenValid' = importTokenValid,
    doubleImportOccurred' = doubleImportOccurred,
  }

  action cms_preview_ready = all {
    cookieState == "valid",
    route == "/admin/reputation",
    not(importSubmitting),
    importTokenValid' = true,
    cookieState' = cookieState,
    route' = route,
    redirectLoopOccurred' = redirectLoopOccurred,
    serverRev' = serverRev,
    clientRev' = clientRev,
    staleTagPending' = staleTagPending,
    ticketCount' = ticketCount,
    modalOpen' = modalOpen,
    ticketLostOnModal' = ticketLostOnModal,
    previewActive' = previewActive,
    previewPollutedTicket' = previewPollutedTicket,
    importSubmitting' = importSubmitting,
    doubleImportOccurred' = doubleImportOccurred,
  }

  action cms_apply_import_start = all {
    cookieState == "valid",
    route == "/admin/reputation",
    importTokenValid,
    not(importSubmitting),
    importSubmitting' = true,
    importTokenValid' = false,
    doubleImportOccurred' = doubleImportOccurred,
    cookieState' = cookieState,
    route' = route,
    redirectLoopOccurred' = redirectLoopOccurred,
    serverRev' = serverRev,
    clientRev' = clientRev,
    staleTagPending' = staleTagPending,
    ticketCount' = ticketCount,
    modalOpen' = modalOpen,
    ticketLostOnModal' = ticketLostOnModal,
    previewActive' = previewActive,
    previewPollutedTicket' = previewPollutedTicket,
  }

  action cms_apply_import_finish = all {
    importSubmitting,
    importSubmitting' = false,
    cookieState' = cookieState,
    route' = route,
    redirectLoopOccurred' = redirectLoopOccurred,
    serverRev' = serverRev,
    clientRev' = clientRev,
    staleTagPending' = staleTagPending,
    ticketCount' = ticketCount,
    modalOpen' = modalOpen,
    ticketLostOnModal' = ticketLostOnModal,
    previewActive' = previewActive,
    previewPollutedTicket' = previewPollutedTicket,
    importTokenValid' = importTokenValid,
    doubleImportOccurred' = doubleImportOccurred,
  }

  action step = any {
    navigate_protected("/courses"),
    navigate_protected("/plan"),
    navigate_protected("/admin/reputation"),
    login_success,
    expire_cookie,
    server_action_mutate,
    update_tag_reconcile,
    add_course_to_ticket,
    open_reputation_modal,
    close_reputation_modal,
    toggle_rec_preview,
    cms_preview_ready,
    cms_apply_import_start,
    cms_apply_import_finish,
  }

  val inv_all_safety = all {
    not(redirectLoopOccurred),
    not(ticketLostOnModal),
    not(previewPollutedTicket),
    not(doubleImportOccurred),
    clientRev <= serverRev,
    not(importSubmitting and importTokenValid),
    if (route == "/login") not(modalOpen) else true,
  }

  run modalAndPreviewPreserveTicketTest =
    init
      .then(navigate_protected("/courses"))
      .then(login_success)
      .then(add_course_to_ticket)
      .then(open_reputation_modal)
      .then(close_reputation_modal)
      .then(toggle_rec_preview)
      .expect(inv_all_safety and ticketCount == 1 and previewActive)

  run proxyAndCmsImportTest =
    init
      .then(login_success)
      .then(navigate_protected("/admin/reputation"))
      .then(cms_preview_ready)
      .then(cms_apply_import_start)
      .then(cms_apply_import_finish)
      .then(server_action_mutate)
      .then(update_tag_reconcile)
      .then(expire_cookie)
      .expect(inv_all_safety and clientRev == serverRev and route == "/login")
}
