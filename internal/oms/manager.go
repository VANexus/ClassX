package oms

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"socl-x/internal/auth"
	"socl-x/internal/clock"
	"socl-x/internal/engineclient"
	"socl-x/internal/jwxt"
	"socl-x/internal/store"
)

const (
	scheduledLeadTrigger = 40 * time.Second
	scheduledUnknownLead = 55 * time.Second
	scheduledMaxOverdue  = 10 * time.Minute
)

type Manager struct {
	store    StorePort
	portal   PortalPort
	engine   EnginePort
	sessions SessionPort
	bus      BusPort
	clk      clock.Clock

	mu             sync.Mutex
	activeRuns     map[string]context.CancelFunc
	lastSeats      map[string]int
	lastWatchPoll  map[string]time.Time
	roundSlots     chan struct{}
	candidateSlots chan struct{}
	rounds         roundPacer
	wg             sync.WaitGroup
	baseCtx        context.Context
}

func NewManager(
	s StorePort,
	portal PortalPort,
	engine EnginePort,
	sessions SessionPort,
	bus BusPort,
	clk clock.Clock,
) *Manager {
	if clk == nil {
		clk = clock.RealClock{}
	}
	return &Manager{
		store:          s,
		portal:         portal,
		engine:         engine,
		sessions:       sessions,
		bus:            bus,
		clk:            clk,
		activeRuns:     make(map[string]context.CancelFunc),
		lastSeats:      make(map[string]int),
		lastWatchPoll:  make(map[string]time.Time),
		roundSlots:     make(chan struct{}, 8),
		candidateSlots: make(chan struct{}, 8),
		baseCtx:        context.Background(),
	}
}

// RecoverOrphans runs at startup before HTTP accepts traffic.
// Pre-dispatch orphans become failed; dispatched orphans reattach to /v3 events or reconcile.
// It NEVER replays a POST submission.
func (m *Manager) RecoverOrphans(ctx context.Context) error {
	nowMs := m.clk.NowUnixMs()
	_, err := m.store.RecoverPreflightOrphans(ctx, nowMs)
	if err != nil {
		return err
	}
	dispatched, err := m.store.ListDispatchedOrphans(ctx)
	if err != nil {
		return err
	}
	for _, job := range dispatched {
		m.reattachOrReconcile(ctx, job)
	}
	return nil
}

func (m *Manager) reattachOrReconcile(ctx context.Context, job store.Job) {
	status, err := m.engine.GetJobStatus(ctx, job.ID)
	if err == nil && status.RunID == job.RunID {
		runCtx, cancel := context.WithCancel(ctx)
		m.mu.Lock()
		if _, exists := m.activeRuns[job.ID]; exists {
			m.mu.Unlock()
			cancel()
			return
		}
		m.activeRuns[job.ID] = cancel
		m.mu.Unlock()
		m.wg.Go(func() {
			defer func() {
				cancel()
				m.mu.Lock()
				delete(m.activeRuns, job.ID)
				m.mu.Unlock()
			}()
			auditCtx := startAudit(runCtx, job, "recovery")
			cookie, _ := m.sessions.Ensure(auditCtx, job.UserID)
			m.ingestAndFinalize(auditCtx, job, cookie, "", job.LastEngineSeq, true)
		})
		return
	}
	// Engine restarted or evicted the job; mark uncertain targets for read-only reconciliation.
	verify := make(map[string]store.JobTarget)
	for _, t := range job.Targets {
		if t.Status != store.TargetSkipped {
			verify[t.ID] = t
		}
	}
	auditCtx := startAudit(ctx, job, "recovery")
	cookie, _ := m.sessions.Ensure(auditCtx, job.UserID)
	m.reconcileAndPersist(auditCtx, job, cookie, "", verify, store.JobFailed)
	m.enqueueJobDossier(auditCtx, job.UserID, job.ID)
}

func (m *Manager) Run(ctx context.Context) {
	m.mu.Lock()
	m.baseCtx = ctx
	m.mu.Unlock()

	var tickerWG sync.WaitGroup
	tickerWG.Go(func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				m.tickScheduled(ctx)
			}
		}
	})
	tickerWG.Go(func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				m.tickWatch(ctx)
			}
		}
	})
	tickerWG.Wait()
	m.wg.Wait()
}

func (m *Manager) tickScheduled(ctx context.Context) {
	if gs, err := m.store.GetGlobalSettings(ctx); err == nil && gs != nil && gs.DispatchPaused {
		return
	}
	jobs, err := m.store.ListArmedJobs(ctx)
	if err != nil {
		return
	}
	baseURL := m.portal.BaseURLString()
	frame := clock.CampusFrame{}
	lead := scheduledUnknownLead
	if cal, ok := m.engine.CachedClock(ctx, baseURL); ok {
		frame = clock.CampusFrame{OffsetMs: cal.ServerOffsetMs}
		lead = scheduledLeadTrigger
	}
	for _, job := range jobs {
		if job.Mode != "scheduled" || job.FireAt <= 0 {
			continue
		}
		remaining := frame.RemainingCampus(m.clk, time.UnixMilli(job.FireAt))
		if remaining < -scheduledMaxOverdue {
			// Refuse to fire stale armed jobs after extended downtime.
			_, _ = m.store.CancelJob(ctx, job.UserID, job.ID, "任务已超过开抢窗口 10 分钟，已自动停止", m.clk.NowUnixMs())
			continue
		}
		if remaining <= lead {
			runID := uuid.NewString()
			claimed, err := m.store.ClaimScheduled(ctx, job.ID, runID, m.clk.NowUnixMs())
			if err != nil || !claimed {
				continue
			}
			job.RunID = runID
			job.Status = store.JobRunningPreflight
			m.launchJob(ctx, job, job.FireAt, true, "scheduled")
		}
	}
}

func (m *Manager) FireNow(ctx context.Context, userID, jobID string) error {
	if gs, err := m.store.GetGlobalSettings(ctx); err == nil && gs != nil && gs.DispatchPaused {
		return errors.New("全站抢课已暂停（熔断保护中）")
	}
	job, err := m.store.GetJob(ctx, userID, jobID)
	if err != nil {
		return err
	}
	if job.Status == store.JobRunningPreflight || job.Status == store.JobRunningDispatched || job.Status == store.JobReconciling {
		return errors.New("任务正在执行，请勿重复提交")
	}
	if job.PersonalRound != 0 && m.clk.NowUnixMs() < job.FireAt {
		return errors.New("个人定时任务尚未到开抢时间")
	}
	if job.Mode == "scheduled" && job.FireAt <= 0 {
		return errors.New("开抢时间待定，暂不能执行定时任务")
	}
	if job.Status == store.JobArmed && job.Mode == "scheduled" {
		return errors.New("定时任务已武装，正在等待自动执行")
	}

	runID := uuid.NewString()
	claimed, err := m.store.ClaimImmediate(ctx, userID, jobID, runID, m.clk.NowUnixMs())
	if err != nil {
		return errors.New("任务已执行或状态已变化，请核对已选课表")
	}

	m.mu.Lock()
	parent := m.baseCtx
	m.mu.Unlock()
	m.launchJob(parent, *claimed, m.clk.NowUnixMs(), false, "manual")
	return nil
}

// Cancel cancels an armed, preflight, or dispatched job safely without masking partial fills.
func (m *Manager) Cancel(ctx context.Context, userID, jobID, reason string) error {
	if reason == "" {
		reason = "用户手动取消"
	}
	prev, err := m.store.CancelJob(ctx, userID, jobID, reason, m.clk.NowUnixMs())
	if err != nil {
		return err
	}
	m.mu.Lock()
	cancel := m.activeRuns[jobID]
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if prev == store.JobRunningPreflight || prev == store.JobRunningDispatched {
		// Always issue scoped engine cancel (creates (job_id, run_id) tombstone if dispatched call is in flight).
		runID := ""
		if cur, e := m.store.GetJob(ctx, userID, jobID); e == nil && cur != nil {
			runID = cur.RunID
		}
		_ = m.engine.CancelJob(ctx, jobID, runID)
	}
	if prev == store.JobRunningDispatched {
		m.publish(ctx, userID, "job_audit", map[string]any{"jobId": jobID, "stage": "failed", "detail": "已请求取消，等待引擎收尾"})
		return nil
	}
	finalStatus := store.JobCancelled
	if updated, e := m.store.GetJob(ctx, userID, jobID); e == nil && updated != nil {
		finalStatus = updated.Status
	}
	m.publish(ctx, userID, "job_finished", map[string]any{"jobId": jobID, "status": finalStatus, "reason": reason})
	return nil
}

// AbortActiveJobs forcibly cancels live in-process goroutines and sends scoped engine cancels
// even when DB status was already transitioned atomically by KickUser.
func (m *Manager) AbortActiveJobs(ctx context.Context, userID string, ids []string, reason string) {
	for _, id := range ids {
		m.mu.Lock()
		cancel := m.activeRuns[id]
		m.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		runID := ""
		if cur, e := m.store.GetJob(ctx, userID, id); e == nil && cur != nil {
			runID = cur.RunID
		}
		if m.engine != nil {
			_ = m.engine.CancelJob(ctx, id, runID)
		}
		m.publish(ctx, userID, "job_audit", map[string]any{"jobId": id, "stage": "failed", "detail": reason})
	}
}

// CancelPreflightIDs cancels global running_preflight jobs invalidated by admin schedule updates.
func (m *Manager) CancelPreflightIDs(ctx context.Context, ids []string, reason string) {
	for _, id := range ids {
		m.mu.Lock()
		cancel := m.activeRuns[id]
		m.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		_ = m.engine.CancelJob(ctx, id, "")
	}
}

// launchJob registers activeRuns BEFORE spawning the goroutine, closing the claim->register cancel race.
func (m *Manager) launchJob(parent context.Context, job store.Job, fireAtUnixMs int64, timed bool, source string) {
	runCtx, cancel := context.WithCancel(startAudit(parent, job, source))
	m.mu.Lock()
	if _, active := m.activeRuns[job.ID]; active {
		m.mu.Unlock()
		cancel()
		return
	}
	m.activeRuns[job.ID] = cancel
	m.mu.Unlock()

	m.wg.Go(func() {
		defer func() {
			cancel()
			m.mu.Lock()
			delete(m.activeRuns, job.ID)
			m.mu.Unlock()
		}()
		m.executeJob(runCtx, job, fireAtUnixMs, timed)
	})
}

func (m *Manager) executeJob(ctx context.Context, job store.Job, fireAtUnixMs int64, timed bool) {
	failPreflight := func(status, reason string) {
		persist, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = m.record(ctx, "failed", reason, time.Time{})
		_ = m.store.FinalizePreflightFailure(persist, job.ID, job.RunID, status, reason, m.clk.NowUnixMs())
		m.publish(persist, job.UserID, "job_finished", map[string]any{"jobId": job.ID, "status": status, "reason": reason})
		m.enqueueJobDossier(persist, job.UserID, job.ID)
	}

	_ = m.record(ctx, "started", fmt.Sprintf("计划时间 %s", time.UnixMilli(job.FireAt).In(clock.CampusTZ).Format("01-02 15:04:05")), time.Time{})

	groupMap := make(map[string][]store.JobTarget)
	done := make(map[string]bool)
	for _, t := range job.Targets {
		if t.Status == store.TargetSubmitted {
			done[t.GroupKey] = true
		}
		if _, ok := groupMap[t.GroupKey]; !ok {
			groupMap[t.GroupKey] = nil
		}
		if t.Status == store.TargetPending {
			groupMap[t.GroupKey] = append(groupMap[t.GroupKey], t)
		}
	}
	for key, items := range groupMap {
		if done[key] {
			delete(groupMap, key)
		} else if len(items) == 0 {
			failPreflight(store.JobFailed, "存在未成功且无待提交目标的志愿组，请核对结果")
			return
		}
	}
	if len(groupMap) == 0 {
		if len(done) == 0 {
			failPreflight(store.JobFailed, "没有可提交的志愿")
			return
		}
		_ = m.store.FinalizePreflightFailure(ctx, job.ID, job.RunID, store.JobSucceeded, "", m.clk.NowUnixMs())
		return
	}

	gs, gsErr := m.store.GetGlobalSettings(ctx)
	selectionTerm := jwxt.SelectionTerm
	if gsErr == nil && gs.SelectionTerm != "" {
		selectionTerm = gs.SelectionTerm
	}
	required := jwxt.RoundRequirement{Number: job.PersonalRound, Term: selectionTerm}
	if job.Mode == "scheduled" && job.PersonalRound == 0 {
		if gsErr != nil || gs.FireAt <= 0 || job.FireAt != gs.FireAt {
			failPreflight(store.JobFailed, "定时任务时间已变更或待定，请重新确认")
			return
		}
		if gs.FireMode == "auto" {
			required = jwxt.RoundRequirement{Number: gs.RoundNumber, Term: selectionTerm, PublishedStart: gs.FireAt}
		}
	}

	campusAt := time.UnixMilli(fireAtUnixMs)
	label := "按时间匹配可选批次"
	if required.Number != 0 {
		label = fmt.Sprintf("第 %d 轮", required.Number)
	}
	_ = m.record(ctx, "round", label, time.Time{})

	var cookie string
	var cal engineclient.CalibrationResult
	var err error
	if timed {
		cookie, cal, err = m.scheduledChecks(ctx, job.UserID, campusAt)
	} else {
		started := m.clk.Now()
		cookie, err = m.checkedSession(ctx, job.UserID)
		if err == nil {
			_ = m.record(ctx, "login", "教务登录有效", started)
		}
	}
	if ctx.Err() != nil {
		failPreflight(store.JobCancelled, "任务已取消，未提交")
		return
	}
	if err != nil {
		failPreflight(store.JobFailed, err.Error())
		return
	}
	frame := clock.CampusFrame{OffsetMs: cal.ServerOffsetMs}
	if !timed {
		if now := frame.CampusNow(m.clk); campusAt.Before(now) {
			campusAt = now
		}
	}

	ordered := make([]groupOrder, 0, len(groupMap))
	for gk, items := range groupMap {
		sort.Slice(items, func(i, j int) bool { return items[i].Priority < items[j].Priority })
		ordered = append(ordered, groupOrder{key: gk, minPrio: items[0].Priority, items: items})
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].minPrio != ordered[j].minPrio {
			return ordered[i].minPrio < ordered[j].minPrio
		}
		return ordered[i].key < ordered[j].key
	})

	// Dedicated roundSlots pool prevents candidate checks from starving T=0 opening probes.
	lookup := func(probe context.Context) (string, error) {
		select {
		case m.roundSlots <- struct{}{}:
			defer func() { <-m.roundSlots }()
		case <-probe.Done():
			return "", probe.Err()
		}
		start := time.Now()
		id, e := m.portal.PrepareScheduledSubmission(probe, cookie, campusAt, required)
		if !timed {
			if e == nil {
				_ = m.record(ctx, "batch_ready", "确认可选批次", start)
			} else {
				_ = m.record(ctx, "batch_stop", "本次未确认可选批次", start)
			}
		}
		return id, e
	}

	prepare := func() (string, []engineclient.TargetGroup, []candidateOutcome, error) {
		var batch string
		var e error
		opens := frame.HostTimeFor(campusAt)
		if timed {
			batch, e = m.rounds.waitForRound(ctx, opens, roundKey{at: campusAt.UnixMilli(), number: required.Number}, lookup, func(stage, detail string, started time.Time) {
				_ = m.record(ctx, stage, detail, started)
			})
		} else {
			batch, e = lookup(ctx)
		}
		if e != nil {
			return "", nil, nil, e
		}
		if time.Until(opens) < 500*time.Millisecond {
			go func() {
				_ = m.engine.Warm(ctx, job.ID, m.portal.BaseURLString(), min(len(ordered), max(1, job.MaxConcurrentGroups)))
			}()
		}
		groups, failures, e := m.checkGroups(ctx, cookie, batch, ordered, opens)
		return batch, groups, failures, e
	}

	batch, groups, candFailures, err := prepare()
	if errors.Is(err, jwxt.ErrSession) || errors.Is(err, auth.ErrPortalSession) {
		_ = m.record(ctx, "session_expired", "会话失效，重新验证", time.Time{})
		cookie, err = m.checkedSession(ctx, job.UserID)
		if err == nil {
			batch, groups, candFailures, err = prepare()
		}
	}
	if ctx.Err() != nil {
		failPreflight(store.JobCancelled, "任务已取消，未提交")
		return
	}
	if err != nil {
		failPreflight(store.JobFailed, err.Error())
		return
	}

	if timed && job.PersonalRound == 0 {
		current, e := m.store.GetGlobalSettings(ctx)
		if e != nil || current.FireAt != job.FireAt || (current.FireMode == "auto" && current.RoundNumber != required.Number) || (current.FireMode != "auto" && required.Number != 0) {
			failPreflight(store.JobFailed, "开抢时间或目标轮次已变更，未提交")
			return
		}
	}

	// Only persist candidate preflight rejections once we are genuinely dispatching.
	for _, f := range candFailures {
		_ = m.store.UpdateTargetFailure(ctx, f.target.ID, f.err.Error(), m.clk.NowUnixMs())
	}

	if err := m.record(ctx, "dispatch", fmt.Sprintf("向引擎交付 %d 个志愿组", len(groups)), time.Time{}); err != nil {
		failPreflight(store.JobFailed, "执行记录保存失败，未提交")
		return
	}
	if err := m.store.MarkDispatched(ctx, job.ID, job.RunID, m.clk.NowUnixMs()); err != nil {
		failPreflight(store.JobCancelled, "任务状态已变化，未提交")
		return
	}

	req := engineclient.ExecuteJobRequest{
		RequireCalibration:  timed,
		ServerOffsetMs:      cal.ServerOffsetMs,
		RTTP50Us:            cal.RTTP50Us,
		JobID:               job.ID,
		RunID:               job.RunID,
		BaseURL:             m.portal.BaseURLString(),
		JSESSIONID:          cookie,
		BatchID:             batch,
		FireAtUnixMs:        fireAtUnixMs,
		LeadMs:              job.LeadMs,
		WaveIntervalMs:      job.WaveIntervalMs,
		MaxWaves:            job.MaxWaves,
		MaxConcurrentGroups: job.MaxConcurrentGroups,
		FallbackOnConflict:  job.FallbackOnConflict,
		Groups:              groups,
	}

	if err := m.engine.ExecuteJob(context.WithoutCancel(ctx), req); err != nil {
		verify := make(map[string]store.JobTarget)
		for _, g := range groups {
			for _, c := range g.Candidates {
				verify[c.TargetID] = targetByID(job.Targets, c.TargetID)
			}
		}
		_ = m.store.FinalizeAfterEngine(context.WithoutCancel(ctx), job.ID, job.RunID, store.JobFailed, "引擎未确认接收，需核对课表，禁止重放", 0, true, m.clk.NowUnixMs())
		m.reconcileAndPersist(ctx, job, cookie, batch, verify, store.JobFailed)
		m.enqueueJobDossier(ctx, job.UserID, job.ID)
		return
	}

	m.ingestAndFinalize(ctx, job, cookie, batch, 0, false)
}

func targetByID(targets []store.JobTarget, id string) store.JobTarget {
	for _, t := range targets {
		if t.ID == id {
			return t
		}
	}
	return store.JobTarget{ID: id}
}

func (m *Manager) ingestAndFinalize(ctx context.Context, job store.Job, cookie, batch string, startSeq uint64, isRecovery bool) {
	cursor := startSeq
	verify := make(map[string]store.JobTarget)
	finished := false
	finalStatus := store.JobFailed
	lastCircuitReason := ""

	// Reconnect on transient UDS drops until JobFinished arrives (never replays POST).
	for retry := 0; retry < 5 && !finished; retry++ {
		if retry > 0 {
			if waitFor(context.WithoutCancel(ctx), time.Duration(retry)*200*time.Millisecond) != nil {
				break
			}
		}
		err := m.engine.StreamEvents(context.WithoutCancel(ctx), job.ID, cursor, func(evt engineclient.ExecutionEvent) error {
			if evt.JobID != job.ID {
				return nil
			}
			if evt.Seq > cursor {
				cursor = evt.Seq
			}
			switch evt.Type {
			case "attempt_result":
				_, _ = m.store.RecordAttemptAndTransition(context.WithoutCancel(ctx), store.Attempt{
					JobID:       evt.JobID,
					RunID:       job.RunID,
					EngineSeq:   evt.Seq,
					TargetID:    evt.TargetID,
					GroupKey:    evt.GroupKey,
					ClassID:     evt.ClassID,
					Wave:        evt.Wave,
					StatusCode:  evt.StatusCode,
					Success:     evt.Success,
					Outcome:     evt.Outcome,
					Message:     evt.Message,
					LatencyUs:   evt.LatencyUs,
					RequestedAt: evt.AtUnixMs,
				}, evt.Outcome == "filled", evt.Seq, m.clk.NowUnixMs())
				if outcomeNeedsReconcile(evt.Outcome, evt.Success) {
					verify[evt.TargetID] = targetByID(job.Targets, evt.TargetID)
				}
			case "circuit_tripped":
				lastCircuitReason = evt.Reason
				_ = m.store.UpdateEngineCursor(context.WithoutCancel(ctx), job.ID, job.RunID, evt.Seq, m.clk.NowUnixMs())
			case "job_finished":
				finished = true
				finalStatus = evt.Status
			default:
				_ = m.store.UpdateEngineCursor(context.WithoutCancel(ctx), job.ID, job.RunID, evt.Seq, m.clk.NowUnixMs())
			}

			detail := evt.Status
			switch evt.Type {
			case "wave_fired":
				detail = fmt.Sprintf("教学班 %s · 第 %d 波", evt.ClassID, evt.Wave)
			case "attempt_result":
				detail = fmt.Sprintf("%s · HTTP %d · %d µs", evt.Outcome, evt.StatusCode, evt.LatencyUs)
			case "warmup_ready":
				detail = fmt.Sprintf("已建立 %d 个连接", evt.Groups)
			case "circuit_tripped":
				detail = evt.Reason
			}
			m.recordEngine(ctx, evt.Type, detail, evt.AtUnixMs)
			// Unified camelCase telemetry payload for the frontend.
			m.publish(ctx, job.UserID, evt.Type, map[string]any{
				"jobId":      evt.JobID,
				"runId":      job.RunID,
				"seq":        evt.Seq,
				"groupKey":   evt.GroupKey,
				"targetId":   evt.TargetID,
				"classId":    evt.ClassID,
				"wave":       evt.Wave,
				"statusCode": evt.StatusCode,
				"success":    evt.Success,
				"outcome":    evt.Outcome,
				"message":    evt.Message,
				"latencyUs":  evt.LatencyUs,
				"reason":     evt.Reason,
				"status":     evt.Status,
			})
			return nil
		})
		if err == nil {
			break
		}
		if errors.Is(err, engineclient.ErrNotFound) {
			break
		}
	}

	if !finished {
		for _, t := range job.Targets {
			if t.Status != store.TargetSkipped {
				verify[t.ID] = t
			}
		}
		if lastCircuitReason == "" {
			lastCircuitReason = "引擎事件中断，需核对课表，禁止重放"
		}
	}

	persistCtx, pCancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer pCancel()
	markRec := len(verify) > 0
	reason := lastCircuitReason
	if finalStatus == store.JobSucceeded || finalStatus == store.JobPartial {
		reason = ""
	}
	_ = m.store.FinalizeAfterEngine(persistCtx, job.ID, job.RunID, finalStatus, reason, cursor, markRec, m.clk.NowUnixMs())
	if markRec {
		m.reconcileAndPersist(ctx, job, cookie, batch, verify, finalStatus)
	}
	if finished || isRecovery {
		_ = m.engine.AckJob(persistCtx, job.ID)
	}

	// Continuous watch re-arms unfilled groups only when no auth/rate-limit circuit breaker tripped.
	if job.Mode == "watch" && job.WatchPolicy == store.WatchContinuous && lastCircuitReason == "" && ctx.Err() == nil {
		if refreshed, err := m.store.GetJob(persistCtx, job.UserID, job.ID); err == nil {
			if refreshed.Status == store.JobFailed || refreshed.Status == store.JobPartial {
				_, _ = m.store.RearmWatchJob(persistCtx, job.ID, m.clk.NowUnixMs())
			}
		}
	}
	m.enqueueJobDossier(ctx, job.UserID, job.ID)
}
