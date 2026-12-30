package oms

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"socl-x/internal/jwxt"
	"socl-x/internal/schedule"
	"socl-x/internal/store"
)

func outcomeNeedsReconcile(outcome string, success bool) bool {
	if success {
		return true
	}
	switch outcome {
	case "filled", "duplicate", "transport_error", "invalid_response", "busy", "conflict_or_error":
		return true
	default:
		return false
	}
}

func normText(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, " ", ""))
}

func slotsEqual(a, b string) bool {
	sa := schedule.ParseSlots(a)
	sb := schedule.ParseSlots(b)
	if len(sa) == 0 || len(sa) != len(sb) {
		return false
	}
	for i := range sa {
		if sa[i].DayOfWeek != sb[i].DayOfWeek || sa[i].WeekMask != sb[i].WeekMask || sa[i].PeriodMask != sb[i].PeriodMask {
			return false
		}
	}
	return true
}

// matchEnrolled performs tiered verification:
// 1. exact_class_id when the portal row exposes xstkOper('<classId>').
// 2. fallback_course_schedule when ClassID is absent (e.g. 只可选课 batches without drop links).
func matchEnrolled(target store.JobTarget, rows []jwxt.EnrolledCourse) (matched bool, level string) {
	for _, r := range rows {
		if r.ClassID != "" && r.ClassID == target.ClassID {
			return true, store.ReconcileExactClassID
		}
	}
	for _, r := range rows {
		if r.ClassID != "" {
			continue
		}
		if normText(r.CourseName) != "" && normText(r.CourseName) == normText(target.CourseName) &&
			(normText(target.Teacher) == "" || strings.Contains(normText(r.Teacher), normText(target.Teacher))) &&
			(target.ScheduleRaw == "" || slotsEqual(r.ScheduleRaw, target.ScheduleRaw)) {
			return true, store.ReconcileFallbackCourse
		}
	}
	return false, store.ReconcileUnconfirmed
}

func (m *Manager) reconcileAndPersist(ctx context.Context, job store.Job, cookie, batch string, verify map[string]store.JobTarget, finalStatus string) {
	if len(verify) == 0 {
		return
	}
	started := m.clk.Now()
	probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()

	pending := make(map[string]store.JobTarget, len(verify))
	for k, v := range verify {
		pending[k] = v
	}

	var updates []store.ReconciliationUpdate
	pauses := []time.Duration{0, 700 * time.Millisecond, 2 * time.Second}
	for _, pause := range pauses {
		if waitFor(probeCtx, pause) != nil {
			break
		}
		var rows []jwxt.EnrolledCourse
		var err error
		if batch != "" {
			rows, err = m.portal.ReadResults(probeCtx, cookie, batch)
		} else {
			// Crash-recovery path has no cached batch ID; fall back to live Timetable discovery.
			rows, err = m.portal.Timetable(probeCtx, cookie)
		}
		if errors.Is(err, jwxt.ErrPortalDenied) || errors.Is(err, jwxt.ErrSession) {
			break
		}
		if err != nil {
			continue
		}
		for id, t := range pending {
			if ok, level := matchEnrolled(t, rows); ok {
				label := "教务课表精确确认教学班 " + t.ClassID
				if level == store.ReconcileFallbackCourse {
					label = "教务课表按课程/教师/时间降级确认 " + t.CourseName
				}
				_ = m.record(ctx, "confirmed", label, started)
				updates = append(updates, store.ReconciliationUpdate{
					ClassID:        t.ClassID,
					TargetID:       t.ID,
					GroupKey:       t.GroupKey,
					Confirmed:      true,
					ReconcileLevel: level,
					Detail:         label,
				})
				delete(pending, id)
			}
		}
		if len(pending) == 0 {
			break
		}
	}

	for _, t := range pending {
		detail := fmt.Sprintf("课表暂未确认教学班 %s，请人工核对，未重复提交", t.ClassID)
		_ = m.record(ctx, "unconfirmed", detail, started)
		updates = append(updates, store.ReconciliationUpdate{
			ClassID:        t.ClassID,
			TargetID:       t.ID,
			GroupKey:       t.GroupKey,
			Confirmed:      false,
			ReconcileLevel: store.ReconcileUnconfirmed,
			Detail:         detail,
		})
	}

	persistCtx, pCancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer pCancel()
	_ = m.store.ApplyReconciliation(persistCtx, job.ID, job.RunID, updates, finalStatus, m.clk.NowUnixMs())
}
