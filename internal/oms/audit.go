package oms

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/google/uuid"
	"socl-x/internal/archive"
	"socl-x/internal/store"
)

type auditKey struct{}

type runAudit struct {
	jobID  string
	userID string
	source string
	runID  string
}

func startAudit(ctx context.Context, job store.Job, source string) context.Context {
	a := &runAudit{jobID: job.ID, userID: job.UserID, source: source, runID: job.RunID}
	if a.runID == "" {
		a.runID = uuid.NewString()
	}
	return context.WithValue(ctx, auditKey{}, a)
}

func auditFrom(ctx context.Context) *runAudit {
	a, _ := ctx.Value(auditKey{}).(*runAudit)
	return a
}

func (m *Manager) publish(ctx context.Context, userID, eventType string, payload any) {
	if m.bus == nil {
		return
	}
	pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	_, _ = m.bus.PublishUserEvent(pubCtx, userID, eventType, payload)
}

func (m *Manager) record(ctx context.Context, stage, detail string, start time.Time) error {
	return m.recordAt(ctx, stage, detail, start, m.clk.Now())
}

func (m *Manager) recordEngine(ctx context.Context, stage, detail string, atUnixMs int64) {
	_ = m.recordAt(ctx, stage, detail, time.Time{}, time.UnixMilli(atUnixMs))
}

func (m *Manager) recordAt(ctx context.Context, stage, detail string, start, now time.Time) error {
	a := auditFrom(ctx)
	if a == nil {
		return nil
	}
	e := store.JobEvent{
		JobID:  a.jobID,
		RunID:  a.runID,
		Source: a.source,
		Stage:  stage,
		Detail: detail,
		AtMS:   now.UnixMilli(),
	}
	if !start.IsZero() {
		e.ElapsedUS = now.Sub(start).Microseconds()
	}
	persist, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := m.store.AddJobEvent(persist, e); err != nil {
		log.Print("执行审计写入失败")
		return err
	}
	m.publish(persist, a.userID, "job_audit", e)
	return nil
}

func (m *Manager) enqueueJobDossier(ctx context.Context, userID, jobID string) {
	persist, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	j, err := m.store.GetJob(persist, userID, jobID)
	if err != nil {
		return
	}
	attempts, _ := m.store.ListAttempts(persist, userID, jobID)
	events, _ := m.store.JobEvents(persist, userID, jobID)
	tb, _ := json.Marshal(j.Targets)
	ab, _ := json.Marshal(attempts)
	eb, _ := json.Marshal(events)
	doc := archive.JobDossier{
		JobID:      j.ID,
		UserID:     j.UserID,
		RunID:      j.RunID,
		Name:       j.Name,
		Mode:       j.Mode,
		Status:     j.Status,
		LastError:  j.LastError,
		Targets:    tb,
		Attempts:   ab,
		Events:     eb,
		ArchivedAt: m.clk.NowUnixMs(),
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return
	}
	_ = m.store.EnqueueOutbox(persist, "job_dossier", raw, m.clk.NowUnixMs())
}
