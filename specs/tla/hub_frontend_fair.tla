---- MODULE hub_frontend_fair ----
EXTENDS hub_frontend

vars == <<
  cookieState, route, redirectLoopOccurred, serverRev, clientRev,
  staleTagPending, ticketCount, modalOpen, ticketLostOnModal,
  previewActive, previewPollutedTicket, importSubmitting,
  importTokenValid, doubleImportOccurred
>>

StateConstraint ==
  serverRev <= 2 /\ ticketCount <= 2

FairSpec ==
  q_init
    /\ [][q_step]_vars
    /\ WF_vars(update_tag_reconcile)
    /\ WF_vars(cms_apply_import_finish)

live_update_tag_converges ==
  [](staleTagPending => <>~staleTagPending)

live_import_settles ==
  [](importSubmitting => <>~importSubmitting)
====
