package oms

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"socl-x/internal/jwxt"
	"socl-x/internal/store"
)

type auditKey struct{}
type runAudit struct {
	manager                   *Manager
	jobID, userID, source, id string
}

func (m *Manager) startAudit(ctx context.Context, job store.Job, source string) context.Context {
	a := &runAudit{manager: m, jobID: job.ID, userID: job.UserID, source: source, id: uuid.NewString()}
	return context.WithValue(ctx, auditKey{}, a)
}

// Only locally constructed descriptions are allowed here. Never include portal
// bodies, request objects, user credentials, or unfiltered transport errors.
func record(ctx context.Context, stage, detail string, start time.Time) error {
	return recordAt(ctx, stage, detail, start, time.Now())
}
func recordEngine(ctx context.Context, stage, detail string, at int64) {
	_ = recordAt(ctx, stage, detail, time.Time{}, time.UnixMilli(at))
}
func recordAt(ctx context.Context, stage, detail string, start, now time.Time) error {
	a, _ := ctx.Value(auditKey{}).(*runAudit)
	if a == nil {
		return nil
	}
	e := store.JobEvent{JobID: a.jobID, RunID: a.id, Source: a.source, Stage: stage, Detail: detail, AtMS: now.UnixMilli()}
	if !start.IsZero() {
		e.ElapsedUS = now.Sub(start).Microseconds()
	}
	persist, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := a.manager.store.AddJobEvent(persist, e); err != nil {
		log.Print("执行审计写入失败")
		return err
	}
	a.manager.hub.Publish(a.userID, "job_audit", e)
	return nil
}

func (m *Manager) reconcile(ctx context.Context, cookie, batch string, classes map[string]bool) {
	if len(classes) == 0 {
		return
	}
	probe, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	started := time.Now()
	for _, pause := range []time.Duration{0, 700 * time.Millisecond, 2 * time.Second} {
		if waitFor(probe, pause) != nil {
			break
		}
		rows, err := m.jwxt.ReadResults(probe, cookie, batch)
		if errors.Is(err, jwxt.ErrPortalDenied) || errors.Is(err, jwxt.ErrSession) {
			break
		}
		if err != nil {
			continue
		}
		for _, row := range rows {
			if row.ClassID != "" && classes[row.ClassID] {
				record(ctx, "confirmed", fmt.Sprintf("教务课表已确认教学班 %s", row.ClassID), started)
				delete(classes, row.ClassID)
			}
		}
		if len(classes) == 0 {
			return
		}
	}
	for id := range classes {
		record(ctx, "unconfirmed", "课表暂未确认教学班 "+id+"，请人工核对，未重复提交", started)
	}
}
