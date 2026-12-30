package oms

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/google/uuid"
	"socl-x/internal/archive"
	"socl-x/internal/store"
)

// tickWatch groups armed watch jobs by userID so each account issues at most one
// SyncCourses call per interval, respecting per-job watchIntervalMs (min 500ms).
func (m *Manager) tickWatch(ctx context.Context) {
	if gs, err := m.store.GetGlobalSettings(ctx); err == nil && gs != nil && gs.DispatchPaused {
		return
	}
	jobs, err := m.store.ListArmedJobs(ctx)
	if err != nil {
		return
	}
	byUser := make(map[string][]store.Job)
	minInterval := make(map[string]time.Duration)
	for _, j := range jobs {
		if j.Mode != "watch" {
			continue
		}
		byUser[j.UserID] = append(byUser[j.UserID], j)
		d := time.Duration(max(500, j.WatchIntervalMs)) * time.Millisecond
		if cur, ok := minInterval[j.UserID]; !ok || d < cur {
			minInterval[j.UserID] = d
		}
	}
	if len(byUser) == 0 {
		return
	}

	now := m.clk.Now()
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for userID, userJobs := range byUser {
		m.mu.Lock()
		last := m.lastWatchPoll[userID]
		due := last.IsZero() || now.Sub(last) >= minInterval[userID]
		if due {
			m.lastWatchPoll[userID] = now
		}
		m.mu.Unlock()
		if !due {
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}
		wg.Go(func() {
			defer func() { <-sem }()
			m.pollUserWatch(ctx, userID, userJobs)
		})
	}
	wg.Wait()
}

func (m *Manager) pollUserWatch(ctx context.Context, userID string, jobs []store.Job) {
	cookie, err := m.sessions.Ensure(ctx, userID)
	if err != nil || cookie == "" {
		return
	}
	courses, err := m.portal.SyncCourses(ctx, "watch:"+userID, cookie)
	if err != nil {
		return
	}
	nowMs := m.clk.NowUnixMs()
	seatByClass := make(map[string]int, len(courses))
	for _, c := range courses {
		seatByClass[c.ClassID] = c.Seats
		key := userID + ":" + c.ClassID
		m.mu.Lock()
		prev, seen := m.lastSeats[key]
		m.lastSeats[key] = c.Seats
		m.mu.Unlock()
		if seen && prev != c.Seats {
			obs := archive.SeatObservation{
				UserID:     userID,
				ClassID:    c.ClassID,
				CourseName: c.CourseName,
				PrevSeats:  prev,
				Seats:      c.Seats,
				Delta:      c.Seats - prev,
				ObservedAt: nowMs,
			}
			if raw, err := json.Marshal(obs); err == nil {
				_ = m.store.EnqueueOutbox(ctx, "seat_observation", raw, nowMs)
			}
			m.publish(ctx, userID, "seat_delta", obs)
		}
	}

	for _, job := range jobs {
		hasOpening := false
		for _, t := range job.Targets {
			if t.Status == store.TargetPending && seatByClass[t.ClassID] > 0 {
				hasOpening = true
				break
			}
		}
		if !hasOpening {
			continue
		}
		runID := uuid.NewString()
		claimed, err := m.store.ClaimWatch(ctx, job.ID, runID, nowMs)
		if err != nil || !claimed {
			continue
		}
		job.RunID = runID
		job.Status = store.JobRunningPreflight
		m.launchJob(ctx, job, nowMs, false, "watch")
	}
}
