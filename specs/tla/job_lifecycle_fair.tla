---- MODULE job_lifecycle_fair ----
EXTENDS job_lifecycle

vars == <<globalRound, globalFireAt, controlAlive, lastAction, jobs>>

StateConstraint ==
  \A id \in JOBS : jobs[id].runId <= 2

FairSpec ==
  q_init
    /\ [][q_step]_vars
    /\ WF_vars(control_recover)
    /\ (\A id \in JOBS : SF_vars(reconcile_and_ack(id)))

live_crash_recovers ==
  []((~controlAlive) => <>controlAlive)

live_finished_eventually_acked ==
  \A id \in JOBS :
    []((jobs[id].engineFinished /\ ~jobs[id].engineAcked) => <>(jobs[id].engineAcked))
====
