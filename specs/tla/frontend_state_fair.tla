---- MODULE frontend_state_fair ----
EXTENDS frontend_state

vars == <<
  currentUser, sseBoundUser, eventsOwner, eventCount, lastEventId,
  clockOffsetMs, sharedJwxtStatus, connectViewStatus, routeDraftId,
  ticketOrigin, sessionStorageHasDraft, modalOpen, fireAt, campusNow,
  acting, submitCount, expiredSubmitOccurred, doubleSubmitOccurred
>>

StateConstraint ==
  lastEventId <= 4 /\ submitCount <= 2

FairSpec ==
  q_init
    /\ [][q_step]_vars
    /\ WF_vars(settle_modal_submit)

live_pending_action_eventually_settles ==
  [](acting => <>~acting)
====
