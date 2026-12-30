---- MODULE round_clock_session_fair ----
EXTENDS round_clock_session

vars == <<
  campusTime, trueOffset, calState, calPhase, timedFired, firedAtCampus,
  targetCampus, pacerBusy, pacerDenied, roundOpen, roundDiscovered,
  noticeReady, prio1, budgetTimerStarted, sfState, callerACancelled,
  callerBResult
>>

StateConstraint == calPhase <= 2

FairSpec ==
  q_init
    /\ [][q_step]_vars
    /\ WF_vars(sf_finish(TRUE) \/ sf_finish(FALSE))

live_sf_eventually_finishes ==
  []((sfState = SfRunning) => <>(sfState \in {SfSucceeded, SfFailed}))

live_caller_b_settled ==
  []((sfState \in {SfSucceeded, SfFailed}) => (callerBResult \in {Passed, Failed}))
====
