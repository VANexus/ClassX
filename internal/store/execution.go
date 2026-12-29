package store

import (
	"context"
	"time"
)

type JobEvent struct {
	ID        int64  `json:"id"`
	JobID     string `json:"jobId"`
	RunID     string `json:"runId"`
	Source    string `json:"source"`
	Stage     string `json:"stage"`
	Detail    string `json:"detail"`
	AtMS      int64  `json:"atMs"`
	ElapsedUS int64  `json:"elapsedUs"`
}

func (s *Store) AddJobEvent(ctx context.Context, e JobEvent) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO job_events(job_id,run_id,source,stage,detail,at_ms,elapsed_us) VALUES(?,?,?,?,?,?,?)", e.JobID, e.RunID, e.Source, e.Stage, e.Detail, e.AtMS, e.ElapsedUS)
	return err
}
func (s *Store) JobEvents(ctx context.Context, userID, jobID string) ([]JobEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT e.id,e.job_id,e.run_id,e.source,e.stage,e.detail,e.at_ms,e.elapsed_us FROM job_events e JOIN jobs j ON j.id=e.job_id WHERE j.user_id=? AND j.id=? ORDER BY e.id DESC LIMIT 300`, userID, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []JobEvent{}
	for rows.Next() {
		var e JobEvent
		if err := rows.Scan(&e.ID, &e.JobID, &e.RunID, &e.Source, &e.Stage, &e.Detail, &e.AtMS, &e.ElapsedUS); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Use the same single-writer state transition as the scheduler. A failed
// preflight may be retried, but an execution with a recorded POST may not.
func (s *Store) ClaimImmediate(ctx context.Context, j Job) (bool, error) {
	r, err := s.db.ExecContext(ctx, `UPDATE jobs SET status='running',last_error='',updated_at=?
 WHERE id=? AND user_id=? AND status=? AND updated_at=? AND fire_at=? AND status IN ('armed','draft','failed')
 AND EXISTS (SELECT 1 FROM job_targets WHERE job_id=jobs.id AND status='pending')
 AND NOT EXISTS(SELECT 1 FROM attempts WHERE job_id=jobs.id)
 AND NOT EXISTS(SELECT 1 FROM job_events WHERE job_id=jobs.id AND stage='dispatch')`,
		time.Now().UnixMilli(), j.ID, j.UserID, j.Status, j.UpdatedAt, j.FireAt)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}
func (s *Store) ArmDraft(ctx context.Context, j Job) (bool, error) {
	r, err := s.db.ExecContext(ctx, `UPDATE jobs SET status='armed', updated_at=? WHERE id=? AND user_id=? AND status='draft' AND fire_at=? AND NOT EXISTS(SELECT 1 FROM attempts WHERE job_id=jobs.id) AND NOT EXISTS(SELECT 1 FROM job_events WHERE job_id=jobs.id AND stage='dispatch')`, time.Now().UnixMilli(), j.ID, j.UserID, j.FireAt)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

func (s *Store) DisarmPending(ctx context.Context, jobID, userID string) (bool, error) {
	r, err := s.db.ExecContext(ctx, `UPDATE jobs SET status='draft',updated_at=? WHERE id=? AND user_id=? AND status='armed'`, time.Now().UnixMilli(), jobID, userID)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}
