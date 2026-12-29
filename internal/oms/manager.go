package oms

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"socl-x/internal/auth"
	"socl-x/internal/engineclient"
	"socl-x/internal/jwxt"
	"socl-x/internal/store"
	"socl-x/internal/telemetry"
)

type Manager struct {
	store    *store.Store
	vault    *auth.Vault
	jwxt     *jwxt.Client
	engine   *engineclient.Client
	hub      *telemetry.Hub
	sessions *jwxt.KeepAlive

	mu         sync.Mutex
	activeRuns map[string]context.CancelFunc
	lastSeats  map[string]int
	batchSlots chan struct{}
	rounds     roundPacer
}

func NewManager(s *store.Store, v *auth.Vault, j *jwxt.Client, e *engineclient.Client, h *telemetry.Hub) *Manager {
	return &Manager{
		store:      s,
		vault:      v,
		jwxt:       j,
		engine:     e,
		hub:        h,
		sessions:   jwxt.NewKeepAlive(s, v, j, h),
		activeRuns: make(map[string]context.CancelFunc),
		lastSeats:  make(map[string]int),
		batchSlots: make(chan struct{}, 8),
	}
}

func (m *Manager) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.tickScheduled(ctx)
			}
		}
	})
	wg.Go(func() {
		ticker := time.NewTicker(1500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.tickWatch(ctx)
			}
		}
	})
	wg.Wait()
}

func (m *Manager) tickScheduled(ctx context.Context) {
	jobs, err := m.store.ListArmedJobs(ctx)
	if err != nil {
		return
	}
	now := time.Now().UnixMilli()
	for _, job := range jobs {
		if job.Mode != "scheduled" || job.FireAt <= 0 {
			continue
		}
		// Hand off to Rust engine at T - 40s (or immediately if overdue/close)
		if job.FireAt-now <= 40_000 {
			claimed, err := m.store.ClaimJob(ctx, job.ID)
			if err != nil || !claimed {
				continue
			}
			go m.executeJob(ctx, job, job.FireAt, true, "scheduled")
		}
	}
}

func (m *Manager) tickWatch(ctx context.Context) {
	jobs, err := m.store.ListArmedJobs(ctx)
	if err != nil {
		return
	}
	for _, job := range jobs {
		if job.Mode != "watch" {
			continue
		}
		acc, err := m.store.GetJwxtAccount(ctx, job.UserID)
		if err != nil || acc.Status != "active" {
			continue
		}
		cookie, err := m.vault.Decrypt(acc.SessionCookieCiphertext)
		if err != nil || cookie == "" {
			continue
		}
		courses, err := m.jwxt.SyncCourses(ctx, job.UserID, cookie)
		if err != nil {
			continue
		}
		_ = m.store.UpsertCourses(ctx, job.UserID, courses)
		seatByClass := make(map[string]int, len(courses))
		for _, c := range courses {
			seatByClass[c.ClassID] = c.Seats
			key := job.UserID + ":" + c.ClassID
			m.mu.Lock()
			prev, seen := m.lastSeats[key]
			m.lastSeats[key] = c.Seats
			m.mu.Unlock()
			if seen && prev != c.Seats {
				_ = m.store.RecordObservation(ctx, job.UserID, c.ClassID, c.Seats)
				m.hub.Publish(job.UserID, "seat_delta", map[string]any{
					"classId":    c.ClassID,
					"courseName": c.CourseName,
					"prevSeats":  prev,
					"seats":      c.Seats,
					"delta":      c.Seats - prev,
				})
			}
		}

		// Trigger immediate Rust execution when any pending target has seats > 0
		hasOpening := false
		for _, t := range job.Targets {
			if t.Status == "pending" && seatByClass[t.ClassID] > 0 {
				hasOpening = true
				break
			}
		}
		if hasOpening {
			claimed, err := m.store.ClaimJob(ctx, job.ID)
			if err == nil && claimed {
				go m.executeJob(ctx, job, time.Now().UnixMilli(), false, "watch")
			}
		}
	}
}

func (m *Manager) FireNow(ctx context.Context, userID, jobID string) error {
	job, err := m.store.GetJob(ctx, userID, jobID)
	if err != nil {
		return err
	}
	if job.Status == "running" {
		return errors.New("任务正在执行，请勿重复提交")
	}
	if job.PersonalRound != 0 && time.Now().UnixMilli() < job.FireAt {
		return errors.New("个人定时任务尚未到开抢时间")
	}
	if job.Mode == "scheduled" && job.FireAt <= 0 {
		return errors.New("开抢时间待定，暂不能执行定时任务")
	}
	if job.Status == "armed" && job.Mode == "scheduled" {
		return errors.New("定时任务已武装，正在等待自动执行")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, active := m.activeRuns[jobID]; active {
		return errors.New("上次执行仍在核验，请稍后查看结果")
	}
	claimed, e := m.store.ClaimImmediate(ctx, *job)
	if e != nil || !claimed {
		return errors.New("任务已执行或状态已变化，请核对已选课表")
	}
	go m.executeJob(context.Background(), *job, time.Now().UnixMilli(), false, "manual")
	return nil
}

func (m *Manager) Cancel(ctx context.Context, jobID string) {
	m.mu.Lock()
	cancel, ok := m.activeRuns[jobID]
	m.mu.Unlock()
	if ok {
		cancel()
	}
	_ = m.engine.CancelJob(ctx, jobID)
	_ = m.store.UpdateJobStatus(ctx, jobID, "cancelled", "用户手动取消")
}

func (m *Manager) executeJob(parent context.Context, job store.Job, fireAtUnixMs int64, timed bool, source string) {
	ctx, cancel := context.WithCancel(m.startAudit(parent, job, source))
	defer cancel()

	m.mu.Lock()
	if _, active := m.activeRuns[job.ID]; active {
		m.mu.Unlock()
		return
	}
	m.activeRuns[job.ID] = cancel
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.activeRuns, job.ID)
		m.mu.Unlock()
	}()

	fail := func(err error) {
		if ctx.Err() != nil {
			return
		}
		record(ctx, "failed", err.Error(), time.Time{})
		_ = m.store.UpdateJobStatus(ctx, job.ID, "failed", err.Error())
		m.hub.Publish(job.UserID, "job_finished", map[string]any{"jobId": job.ID, "status": "failed", "reason": err.Error()})
	}
	record(ctx, "started", fmt.Sprintf("计划时间 %s", time.UnixMilli(job.FireAt).In(time.FixedZone("CST", 8*3600)).Format("01-02 15:04:05")), time.Time{})
	groupMap := make(map[string][]store.JobTarget)
	done := make(map[string]bool)
	for _, t := range job.Targets {
		if t.Status == "submitted" {
			done[t.GroupKey] = true
		}
		if _, ok := groupMap[t.GroupKey]; !ok {
			groupMap[t.GroupKey] = nil
		}
		if t.Status == "pending" {
			groupMap[t.GroupKey] = append(groupMap[t.GroupKey], t)
		}
	}
	for key, items := range groupMap {
		if done[key] {
			delete(groupMap, key)
		} else if len(items) == 0 {
			fail(errors.New("存在未成功且无待提交目标的志愿组，请核对结果"))
			return
		}
	}
	if len(groupMap) == 0 {
		if len(done) == 0 {
			fail(errors.New("没有可提交的志愿"))
			return
		}
		_ = m.store.UpdateJobStatus(ctx, job.ID, "succeeded", "")
		return
	}
	// Login and course browsing never authorize a later submission. Discover
	// the round again using exactly the session handed to the engine.
	required := jwxt.RoundRequirement{Number: job.PersonalRound}
	if job.Mode == "scheduled" && job.PersonalRound == 0 {
		gs, e := m.store.GetGlobalSettings(ctx)
		if e != nil || gs.FireAt <= 0 || job.FireAt != gs.FireAt {
			fail(errors.New("定时任务时间已变更或待定，请重新确认"))
			return
		}
		if gs.FireMode == "auto" {
			required = jwxt.RoundRequirement{Number: gs.RoundNumber, PublishedStart: gs.FireAt}
		}
	}
	at := time.UnixMilli(fireAtUnixMs)
	label := "按时间匹配可选批次"
	if required.Number != 0 {
		label = fmt.Sprintf("第 %d 轮", required.Number)
	}
	record(ctx, "round", label, time.Time{})
	var cookie string
	var clock engineclient.CalibrationResult
	var err error
	if timed {
		cookie, clock, err = m.scheduledChecks(ctx, job.UserID, at)
	} else {
		began := time.Now()
		cookie, err = m.sessions.Ensure(ctx, job.UserID)
		if err == nil {
			record(ctx, "login", "教务登录有效", began)
		}
	}
	if err != nil {
		fail(err)
		return
	}
	if now := time.Now().Add(clock.Offset()); !timed && at.Before(now) {
		at = now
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
	// Only read-only checks may be retried. No course POST has been made here.
	lookup := func(probe context.Context) (string, error) {
		select {
		case m.batchSlots <- struct{}{}:
			defer func() { <-m.batchSlots }()
		case <-probe.Done():
			return "", probe.Err()
		}
		start := time.Now()
		id, e := m.jwxt.PrepareScheduledSubmission(probe, cookie, at, required)
		if !timed {
			if e == nil {
				record(ctx, "batch_ready", "确认可选批次", start)
			} else {
				record(ctx, "batch_stop", "本次未确认可选批次", start)
			}
		}
		return id, e
	}
	prepare := func() (string, []engineclient.TargetGroup, error) {
		var batch string
		var e error
		if timed {
			batch, e = m.rounds.waitForRound(ctx, at.Add(-clock.Offset()), roundKey{at: at.UnixMilli(), number: required.Number}, lookup)
		} else {
			batch, e = lookup(ctx)
		}
		if e != nil {
			return "", nil, e
		}
		opens := at.Add(-clock.Offset())
		if time.Until(opens) < 500*time.Millisecond {
			go func() { _ = m.engine.Warm(ctx, job.ID, m.jwxt.BaseURL) }()
		}
		groups, e := m.checkGroups(ctx, cookie, batch, ordered, opens)
		return batch, groups, e
	}
	batch, groups, err := prepare()
	if errors.Is(err, jwxt.ErrSession) {
		record(ctx, "session_expired", "会话失效，重新验证", time.Time{})
		cookie, err = m.checkedSession(ctx, job.UserID)
		if err == nil {
			batch, groups, err = prepare()
		}
	}

	if err != nil {
		fail(err)
		return
	}
	req := engineclient.ExecuteJobRequest{
		RequireCalibration:  timed,
		ServerOffsetMs:      clock.ServerOffsetMs,
		RTTP50Us:            clock.RTTP50Us,
		JobID:               job.ID,
		BaseURL:             m.jwxt.BaseURL,
		JSESSIONID:          cookie,
		BatchID:             batch,
		FireAtUnixMs:        fireAtUnixMs,
		LeadMs:              job.LeadMs,
		WaveIntervalMs:      job.WaveIntervalMs,
		MaxWaves:            job.MaxWaves,
		MaxConcurrentGroups: job.MaxConcurrentGroups,
		Groups:              groups,
	}

	if ctx.Err() != nil {
		return
	}
	if timed && job.PersonalRound == 0 {
		current, e := m.store.GetGlobalSettings(ctx)
		if e != nil || current.FireAt != job.FireAt || (current.FireMode == "auto" && current.RoundNumber != required.Number) || (current.FireMode != "auto" && required.Number != 0) {
			fail(errors.New("开抢时间或目标轮次已变更，未提交"))
			return
		}
	}
	if record(ctx, "dispatch", fmt.Sprintf("向引擎交付 %d 个志愿组", len(groups)), time.Time{}) != nil {
		fail(errors.New("执行记录保存失败，未提交"))
		return
	}
	if err := m.engine.ExecuteJob(ctx, req); err != nil {
		fail(errors.New("引擎未确认接收，需核对课表，禁止重放"))
		verify := map[string]bool{}
		for _, g := range groups {
			for _, c := range g.Candidates {
				verify[c.ClassID] = true
			}
		}
		m.reconcile(ctx, cookie, batch, verify)
		return
	}
	verify := map[string]bool{}
	finished := false
	_ = m.engine.StreamEvents(ctx, job.ID, func(evt engineclient.ExecutionEvent) {
		if evt.JobID != job.ID {
			return
		}
		if evt.Type == "attempt_result" && (evt.Success || evt.Outcome == "duplicate" || evt.Outcome == "transport_error" || evt.Outcome == "invalid_response") {
			verify[evt.ClassID] = true
		}
		if evt.Type == "job_finished" {
			finished = true
			if evt.Status == "succeeded" && len(groups) < len(ordered) {
				evt.Status = "partial"
			}
		}
		m.handleEngineEvent(ctx, job.UserID, evt)
		detail := evt.Status
		switch evt.Type {
		case "wave_fired":
			detail = fmt.Sprintf("教学班 %s · 第 %d 波", evt.ClassID, evt.Wave)
		case "attempt_result":
			detail = fmt.Sprintf("%s · HTTP %d · %d µs", evt.Outcome, evt.StatusCode, evt.LatencyUs)
		case "warmup_ready":
			detail = fmt.Sprintf("已建立 %d 个连接", evt.Groups)
		}
		recordEngine(ctx, evt.Type, detail, evt.AtUnixMs)
	})
	if !finished && ctx.Err() == nil {
		fail(errors.New("引擎事件中断，需核对课表，禁止重放"))
		for _, g := range groups {
			for _, c := range g.Candidates {
				verify[c.ClassID] = true
			}
		}
	}
	m.reconcile(ctx, cookie, batch, verify)
}

func (m *Manager) handleEngineEvent(ctx context.Context, userID string, evt engineclient.ExecutionEvent) {
	switch evt.Type {
	case "attempt_result":
		_ = m.store.RecordAttempt(ctx, store.Attempt{
			JobID:       evt.JobID,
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
		})
		switch evt.Outcome {
		case "filled":
			_ = m.store.UpdateTargetStatus(ctx, evt.TargetID, "submitted", "")
			_ = m.store.MarkGroupSkippedExcept(ctx, evt.JobID, evt.GroupKey, evt.ClassID)
		case "not_open_yet":
			// The engine may still receive an explicit answer on a later attempt.
		default:
			_ = m.store.UpdateTargetStatus(ctx, evt.TargetID, "failed", evt.Message)
		}
	case "circuit_tripped":
		_ = m.store.UpdateJobStatus(ctx, evt.JobID, "failed", evt.Reason)
	case "job_finished":
		_ = m.store.UpdateJobStatus(ctx, evt.JobID, evt.Status, "")
	}

	m.hub.Publish(userID, evt.Type, evt)
}
