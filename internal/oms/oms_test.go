package oms

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"socl-x/internal/clock"
	"socl-x/internal/engineclient"
	"socl-x/internal/jwxt"
	"socl-x/internal/realtime"
	"socl-x/internal/store"
	"socl-x/internal/store/memory"
)

type stubSessions struct{}

func (stubSessions) Ensure(context.Context, string) (string, error) { return "ck", nil }

type stubPortal struct {
	mu      sync.Mutex
	results []jwxt.EnrolledCourse
	checkFn func(ctx context.Context, classID string) (int, error)
}

func (p *stubPortal) BaseURLString() string { return "http://127.0.0.1:9" }
func (p *stubPortal) SyncCourses(context.Context, string, string) ([]jwxt.CourseRow, error) {
	return nil, nil
}
func (p *stubPortal) PrepareScheduledSubmission(context.Context, string, time.Time, jwxt.RoundRequirement) (string, error) {
	return "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", nil
}
func (p *stubPortal) CheckCandidate(ctx context.Context, _, _, classID string) (int, error) {
	if p.checkFn != nil {
		return p.checkFn(ctx, classID)
	}
	return 1, nil
}
func (p *stubPortal) ReadResults(context.Context, string, string) ([]jwxt.EnrolledCourse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]jwxt.EnrolledCourse(nil), p.results...), nil
}
func (p *stubPortal) Timetable(context.Context, string) ([]jwxt.EnrolledCourse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]jwxt.EnrolledCourse(nil), p.results...), nil
}

type stubEngine struct {
	mu        sync.Mutex
	status    *engineclient.JobStatusResponse
	events    []engineclient.ExecutionEvent
	acked     atomic.Int32
	cancelled atomic.Int32
	executed  atomic.Int32
}

func (e *stubEngine) CachedClock(context.Context, string) (engineclient.CalibrationResult, bool) {
	return engineclient.CalibrationResult{ServerOffsetMs: -23000, RTTP50Us: 1000, RTTP99Us: 2000, Samples: 22}, true
}
func (e *stubEngine) FreshClock(context.Context, string, bool) (engineclient.CalibrationResult, error) {
	return engineclient.CalibrationResult{ServerOffsetMs: -23000, RTTP50Us: 1000, RTTP99Us: 2000, Samples: 22}, nil
}
func (e *stubEngine) Warm(context.Context, string, string, int) error { return nil }
func (e *stubEngine) ExecuteJob(context.Context, engineclient.ExecuteJobRequest) error {
	e.executed.Add(1)
	return nil
}
func (e *stubEngine) GetJobStatus(context.Context, string) (*engineclient.JobStatusResponse, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.status == nil {
		return nil, engineclient.ErrNotFound
	}
	return e.status, nil
}
func (e *stubEngine) CancelJob(context.Context, string, string) error {
	e.cancelled.Add(1)
	return nil
}
func (e *stubEngine) AckJob(context.Context, string) error {
	e.acked.Add(1)
	return nil
}
func (e *stubEngine) StreamEvents(_ context.Context, _ string, afterSeq uint64, onEvent func(engineclient.ExecutionEvent) error) error {
	e.mu.Lock()
	evs := append([]engineclient.ExecutionEvent(nil), e.events...)
	e.mu.Unlock()
	for _, ev := range evs {
		if ev.Seq > afterSeq {
			if err := onEvent(ev); err != nil {
				return err
			}
		}
	}
	return nil
}

func TestCheckGroupsProtectsAllFirstChoicesBeforeTimer(t *testing.T) {
	st := memory.New()
	bus := realtime.NewMemory()
	var g2Prio1Checked atomic.Bool
	portal := &stubPortal{
		checkFn: func(ctx context.Context, classID string) (int, error) {
			if classID == "g2c1" {
				time.Sleep(350 * time.Millisecond)
				g2Prio1Checked.Store(true)
			}
			return 1, nil
		},
	}
	mgr := NewManager(st, portal, &stubEngine{}, stubSessions{}, bus, clock.RealClock{})
	ordered := []groupOrder{
		{key: "g1", minPrio: 1, items: []store.JobTarget{{ID: "t1", GroupKey: "g1", ClassID: "g1c1", Endpoint: "bxxkOper"}, {ID: "t2", GroupKey: "g1", ClassID: "g1c2", Endpoint: "bxxkOper"}}},
		{key: "g2", minPrio: 2, items: []store.JobTarget{{ID: "t3", GroupKey: "g2", ClassID: "g2c1", Endpoint: "bxxkOper"}}},
	}
	groups, failures, err := mgr.checkGroups(context.Background(), "ck", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", ordered, time.Now())
	if err != nil {
		t.Fatalf("checkGroups failed: %v", err)
	}
	if !g2Prio1Checked.Load() {
		t.Fatal("group 2 priority-1 candidate was cancelled before completing")
	}
	if len(groups) != 2 || len(failures) != 0 {
		t.Fatalf("expected 2 groups & 0 failures, got groups=%d failures=%d", len(groups), len(failures))
	}
}

func TestTieredReconciliationWithoutClassID(t *testing.T) {
	st := memory.New()
	bus := realtime.NewMemory()
	u, _, _ := st.EnrollOrGetUser(context.Background(), "s1", "S1", "user", "", false, false, 1)
	job := store.Job{ID: "j1", UserID: u.ID, Name: "Test", Mode: "scheduled", Status: store.JobReconciling, RunID: "r1"}
	targets := []store.JobTarget{
		{ID: "t1", JobID: "j1", GroupKey: "g1", Priority: 1, ClassID: "c1", Endpoint: "bxxkOper", CourseName: "数理统计", Teacher: "张三", ScheduleRaw: "1-16周 星期一 3-4节"},
	}
	_ = st.CreateJob(context.Background(), job, targets, 1)
	_, _ = st.ClaimScheduled(context.Background(), "j1", "r1", 2)
	_ = st.MarkDispatched(context.Background(), "j1", "r1", 3)

	// Portal returns row WITHOUT ClassID (e.g. 只可选课 batch without drop link).
	portal := &stubPortal{
		results: []jwxt.EnrolledCourse{{
			ClassID: "", CourseName: "数理统计", Teacher: "张三", ScheduleRaw: "1-16周 星期一 3-4节",
		}},
	}
	mgr := NewManager(st, portal, &stubEngine{}, stubSessions{}, bus, clock.RealClock{})
	verify := map[string]store.JobTarget{"t1": targets[0]}
	mgr.reconcileAndPersist(context.Background(), job, "ck", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", verify, store.JobFailed)

	got, _ := st.GetJob(context.Background(), u.ID, "j1")
	if got.Status != store.JobSucceeded {
		t.Fatalf("expected reconciled succeeded, got %s", got.Status)
	}
	if got.Targets[0].ReconcileLevel != store.ReconcileFallbackCourse {
		t.Fatalf("expected fallback_course_schedule, got %q", got.Targets[0].ReconcileLevel)
	}
}

func TestRecoverOrphansNeverReplaysAndReattaches(t *testing.T) {
	st := memory.New()
	bus := realtime.NewMemory()
	u, _, _ := st.EnrollOrGetUser(context.Background(), "s1", "S1", "user", "", false, false, 1)

	// Pre-dispatch orphan
	_ = st.CreateJob(context.Background(), store.Job{ID: "pre", UserID: u.ID, Name: "Pre", Mode: "scheduled", Status: store.JobArmed, FireAt: 100}, []store.JobTarget{{ID: "tp", GroupKey: "g1", ClassID: "c1", Endpoint: "bxxkOper"}}, 1)
	_, _ = st.ClaimScheduled(context.Background(), "pre", "rp", 2)

	// Dispatched orphan with engine holding finished status
	_ = st.CreateJob(context.Background(), store.Job{ID: "disp", UserID: u.ID, Name: "Disp", Mode: "scheduled", Status: store.JobArmed, FireAt: 100}, []store.JobTarget{{ID: "td", GroupKey: "g1", ClassID: "c2", Endpoint: "bxxkOper"}}, 1)
	_, _ = st.ClaimScheduled(context.Background(), "disp", "rd", 2)
	_ = st.MarkDispatched(context.Background(), "disp", "rd", 3)

	done := "succeeded"
	eng := &stubEngine{
		status: &engineclient.JobStatusResponse{JobID: "disp", RunID: "rd", State: "finished", LastSeq: 2, FinishedStatus: &done},
		events: []engineclient.ExecutionEvent{
			{Seq: 1, Type: "attempt_result", JobID: "disp", TargetID: "td", GroupKey: "g1", ClassID: "c2", Wave: 1, StatusCode: 200, Success: true, Outcome: "filled"},
			{Seq: 2, Type: "job_finished", JobID: "disp", Status: "succeeded"},
		},
	}
	portal := &stubPortal{results: []jwxt.EnrolledCourse{{ClassID: "c2"}}}
	mgr := NewManager(st, portal, eng, stubSessions{}, bus, clock.RealClock{})
	if err := mgr.RecoverOrphans(context.Background()); err != nil {
		t.Fatal(err)
	}
	mgr.wg.Wait()

	if eng.executed.Load() != 0 {
		t.Fatal("orphan recovery MUST NEVER replay ExecuteJob")
	}
	pre, _ := st.GetJob(context.Background(), u.ID, "pre")
	if pre.Status != store.JobFailed {
		t.Fatalf("pre-dispatch orphan should fail, got %s", pre.Status)
	}
	disp, _ := st.GetJob(context.Background(), u.ID, "disp")
	if disp.Status != store.JobSucceeded {
		t.Fatalf("dispatched orphan should recover to succeeded, got %s", disp.Status)
	}
	if eng.acked.Load() != 1 {
		t.Fatalf("expected AckJob once, got %d", eng.acked.Load())
	}
}

func TestRoundPacerIsolatesRounds(t *testing.T) {
	var p roundPacer
	k4 := roundKey{at: 1000, number: 4}
	k5 := roundKey{at: 2000, number: 5}
	now := time.Now()
	if !p.take(k4, now) {
		t.Fatal("expected k4 take to succeed")
	}
	if p.take(k4, now) {
		t.Fatal("expected k4 second concurrent take to fail")
	}
	// k5 MUST NOT be blocked by k4 being busy or in denial cooldown.
	if !p.take(k5, now) {
		t.Fatal("expected k5 take to succeed independently of k4")
	}
	p.finish(k4, true, now.Add(5*time.Second))
	p.finish(k5, true, time.Time{})
	if p.take(k4, now.Add(time.Second)) {
		t.Fatal("expected k4 to respect cooldown")
	}
	if !p.take(k5, now.Add(time.Second)) {
		t.Fatal("expected k5 unaffected by k4 cooldown")
	}
}

func TestOutcomeNeedsReconcileIncludesBusyAndConflictOrError(t *testing.T) {
	for _, out := range []string{"filled", "duplicate", "transport_error", "invalid_response", "busy", "conflict_or_error"} {
		if !outcomeNeedsReconcile(out, false) {
			t.Errorf("expected outcome %q to trigger reconciliation", out)
		}
	}
	if outcomeNeedsReconcile("full", false) || outcomeNeedsReconcile("not_open_yet", false) {
		t.Error("expected full and not_open_yet to not trigger reconciliation")
	}
	_ = errors.New
}

func TestContinuousWatchPartialFillNeverMaskedOrDeleted(t *testing.T) {
	st := memory.New()
	bus := realtime.NewMemory()
	ctx := context.Background()
	u, _, _ := st.EnrollOrGetUser(ctx, "s1", "S1", "user", "", false, false, 1)

	setupPartialRearmed := func(id string) {
		_ = st.CreateJob(ctx, store.Job{
			ID: id, UserID: u.ID, Name: id, Mode: "watch", WatchPolicy: store.WatchContinuous, Status: store.JobArmed,
		}, []store.JobTarget{
			{ID: id + "-t1", JobID: id, GroupKey: "g1", Priority: 1, ClassID: "c1", Endpoint: "bxxkOper"},
			{ID: id + "-t2", JobID: id, GroupKey: "g2", Priority: 2, ClassID: "c2", Endpoint: "bxxkOper"},
		}, 1)
		_, _ = st.ClaimWatch(ctx, id, "r1", 2)
		_ = st.MarkDispatched(ctx, id, "r1", 3)
		_, _ = st.RecordAttemptAndTransition(ctx, store.Attempt{
			JobID: id, RunID: "r1", EngineSeq: 1, TargetID: id + "-t1", GroupKey: "g1", ClassID: "c1",
			Wave: 1, StatusCode: 200, Success: true, Outcome: "filled",
		}, true, 1, 4)
		_ = st.FinalizeAfterEngine(ctx, id, "r1", store.JobPartial, "", 2, false, 5)
		ok, err := st.RearmWatchJob(ctx, id, 6)
		if err != nil || !ok {
			t.Fatalf("RearmWatchJob(%s): ok=%v err=%v", id, ok, err)
		}
	}

	// Case 1: cancel after watch_rearm preserves partial and forbids delete (archives instead).
	setupPartialRearmed("w-cancel")
	mgr := NewManager(st, &stubPortal{}, &stubEngine{}, stubSessions{}, bus, clock.RealClock{})
	if err := mgr.Cancel(ctx, u.ID, "w-cancel", "user_cancelled"); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	got, _ := st.GetJob(ctx, u.ID, "w-cancel")
	if got.Status != store.JobPartial {
		t.Fatalf("expected partial after cancel on rearmed watch, got %s", got.Status)
	}
	for _, tgt := range got.Targets {
		if tgt.Status == store.TargetPending {
			t.Fatalf("expected no pending targets after partial cancel, got %+v", tgt)
		}
	}
	action, err := st.ArchiveOrDeleteJob(ctx, u.ID, "w-cancel", 10)
	if err != nil || action != "archived" {
		t.Fatalf("expected archived (never deleted), got action=%s err=%v", action, err)
	}

	// Case 2: preflight failure after watch_rearm preserves partial.
	setupPartialRearmed("w-preflight")
	_, _ = st.ClaimWatch(ctx, "w-preflight", "r2", 7)
	_ = st.FinalizePreflightFailure(ctx, "w-preflight", "r2", store.JobFailed, "preflight_failed", 8)
	got, _ = st.GetJob(ctx, u.ID, "w-preflight")
	if got.Status != store.JobPartial {
		t.Fatalf("expected partial after preflight failure, got %s", got.Status)
	}

	// Case 3: orphan preflight recovery after watch_rearm preserves partial.
	setupPartialRearmed("w-orphan")
	_, _ = st.ClaimWatch(ctx, "w-orphan", "r3", 7)
	if n, err := st.RecoverPreflightOrphans(ctx, 9); err != nil || n != 1 {
		t.Fatalf("RecoverPreflightOrphans: n=%d err=%v", n, err)
	}
	got, _ = st.GetJob(ctx, u.ID, "w-orphan")
	if got.Status != store.JobPartial {
		t.Fatalf("expected partial after orphan recovery, got %s", got.Status)
	}
}

func TestKickPreservesPartialAndAbortsActive(t *testing.T) {
	st := memory.New()
	bus := realtime.NewMemory()
	ctx := context.Background()
	u, _, _ := st.EnrollOrGetUser(ctx, "s2", "S2", "user", "", false, false, 1)
	_ = st.CreateJob(ctx, store.Job{
		ID: "wk", UserID: u.ID, Name: "wk", Mode: "watch", WatchPolicy: store.WatchContinuous, Status: store.JobArmed,
	}, []store.JobTarget{
		{ID: "wk-1", JobID: "wk", GroupKey: "g1", Priority: 1, ClassID: "c1", Endpoint: "bxxkOper"},
		{ID: "wk-2", JobID: "wk", GroupKey: "g2", Priority: 2, ClassID: "c2", Endpoint: "bxxkOper"},
	}, 1)
	_, _ = st.ClaimWatch(ctx, "wk", "r1", 2)
	_ = st.MarkDispatched(ctx, "wk", "r1", 3)
	_, _ = st.RecordAttemptAndTransition(ctx, store.Attempt{
		JobID: "wk", RunID: "r1", EngineSeq: 1, TargetID: "wk-1", GroupKey: "g1", ClassID: "c1",
		Wave: 1, StatusCode: 200, Success: true, Outcome: "filled",
	}, true, 1, 4)
	_ = st.FinalizeAfterEngine(ctx, "wk", "r1", store.JobPartial, "", 2, false, 5)
	_, _ = st.RearmWatchJob(ctx, "wk", 6)

	eng := &stubEngine{}
	mgr := NewManager(st, &stubPortal{}, eng, stubSessions{}, bus, clock.RealClock{})
	ids, err := st.KickUser(ctx, u.ID, 7)
	if err != nil || len(ids) != 1 {
		t.Fatalf("KickUser: ids=%v err=%v", ids, err)
	}
	got, _ := st.GetJob(ctx, u.ID, "wk")
	if got.Status != store.JobPartial {
		t.Fatalf("KickUser must preserve partial fill, got %s", got.Status)
	}
	mgr.AbortActiveJobs(ctx, u.ID, ids, "账号已禁用")
	if eng.cancelled.Load() != 1 {
		t.Fatalf("expected AbortActiveJobs to call engine.CancelJob once, got %d", eng.cancelled.Load())
	}
}

func TestCrashRecoveryReconcilesViaTimetableFallback(t *testing.T) {
	st := memory.New()
	bus := realtime.NewMemory()
	ctx := context.Background()
	u, _, _ := st.EnrollOrGetUser(ctx, "s3", "S3", "user", "", false, false, 1)
	tgt := store.JobTarget{ID: "t1", JobID: "rec1", GroupKey: "g1", Priority: 1, ClassID: "c9", Endpoint: "bxxkOper", CourseName: "编译原理", Teacher: "王五", ScheduleRaw: "1-16周 星期二 1-2节"}
	_ = st.CreateJob(ctx, store.Job{ID: "rec1", UserID: u.ID, Name: "rec", Mode: "scheduled", Status: store.JobArmed, FireAt: 100}, []store.JobTarget{tgt}, 1)
	_, _ = st.ClaimScheduled(ctx, "rec1", "r-rec", 2)
	_ = st.MarkDispatched(ctx, "rec1", "r-rec", 3)

	portal := &stubPortal{results: []jwxt.EnrolledCourse{{ClassID: "c9", CourseName: "编译原理", Teacher: "王五", ScheduleRaw: "1-16周 星期二 1-2节"}}}
	mgr := NewManager(st, portal, &stubEngine{}, stubSessions{}, bus, clock.RealClock{})
	// batch == "" simulates crash recovery where in-memory batch ID was lost.
	mgr.reconcileAndPersist(ctx, store.Job{ID: "rec1", UserID: u.ID, RunID: "r-rec", Targets: []store.JobTarget{tgt}}, "ck", "", map[string]store.JobTarget{"t1": tgt}, store.JobFailed)
	got, _ := st.GetJob(ctx, u.ID, "rec1")
	if got.Status != store.JobSucceeded {
		t.Fatalf("expected timetable fallback reconciliation to succeed, got %s", got.Status)
	}
}
