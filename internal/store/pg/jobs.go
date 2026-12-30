package pg

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"socl-x/internal/store"
)

func (s *Store) CreateJob(ctx context.Context, j store.Job, targets []store.JobTarget, nowMs int64) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if j.WatchPolicy == "" {
		j.WatchPolicy = store.WatchSingleShot
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO jobs (
			id, user_id, name, mode, personal_round, watch_policy, fallback_on_conflict,
			fire_at, lead_ms, wave_interval_ms, max_waves, max_concurrent_groups, watch_interval_ms,
			status, run_id, dispatched_at, last_engine_seq, archived, last_error, version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,'',0,0,FALSE,'',1,$15,$15)`,
		j.ID, j.UserID, j.Name, j.Mode, j.PersonalRound, j.WatchPolicy, j.FallbackOnConflict,
		j.FireAt, j.LeadMs, j.WaveIntervalMs, j.MaxWaves, j.MaxConcurrentGroups, j.WatchIntervalMs,
		j.Status, nowMs,
	); err != nil {
		return err
	}
	for _, t := range targets {
		if _, err := tx.Exec(ctx, `
			INSERT INTO job_targets (
				id, job_id, group_key, priority, class_id, endpoint, course_name, teacher,
				schedule_raw, status, reconcile_level, last_error, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'pending','','',$10)`,
			t.ID, j.ID, t.GroupKey, t.Priority, t.ClassID, t.Endpoint, t.CourseName, t.Teacher,
			t.ScheduleRaw, nowMs,
		); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) UpdateDraftJob(
	ctx context.Context,
	userID, jobID, name, mode, watchPolicy string,
	fallbackOnConflict bool,
	watchIntervalMs int,
	targets []store.JobTarget,
	nowMs int64,
) (*store.Job, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE jobs
		SET name = $1, mode = $2, watch_policy = $3, fallback_on_conflict = $4,
		    watch_interval_ms = $5, version = version + 1, updated_at = $6
		WHERE id = $7 AND user_id = $8 AND status = 'draft'
		  AND dispatched_at = 0 AND NOT EXISTS (SELECT 1 FROM attempts WHERE job_id = jobs.id)`,
		name, mode, watchPolicy, fallbackOnConflict, watchIntervalMs, nowMs, jobID, userID,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, store.ErrConflict
	}
	if _, err := tx.Exec(ctx, `DELETE FROM job_targets WHERE job_id = $1`, jobID); err != nil {
		return nil, err
	}
	for _, t := range targets {
		if _, err := tx.Exec(ctx, `
			INSERT INTO job_targets (
				id, job_id, group_key, priority, class_id, endpoint, course_name, teacher,
				schedule_raw, status, reconcile_level, last_error, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'pending','','',$10)`,
			t.ID, jobID, t.GroupKey, t.Priority, t.ClassID, t.Endpoint, t.CourseName, t.Teacher,
			t.ScheduleRaw, nowMs,
		); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetJob(ctx, userID, jobID)
}

func (s *Store) loadTargetsTx(ctx context.Context, tx pgx.Tx, jobID string) ([]store.JobTarget, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, job_id, group_key, priority, class_id, endpoint, course_name, teacher,
		       schedule_raw, status, reconcile_level, last_error, updated_at
		FROM job_targets WHERE job_id = $1 ORDER BY group_key ASC, priority ASC`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.JobTarget{}
	for rows.Next() {
		var t store.JobTarget
		if err := rows.Scan(&t.ID, &t.JobID, &t.GroupKey, &t.Priority, &t.ClassID, &t.Endpoint, &t.CourseName, &t.Teacher, &t.ScheduleRaw, &t.Status, &t.ReconcileLevel, &t.LastError, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func scanJob(row pgx.Row, withRole bool) (store.Job, error) {
	var j store.Job
	var err error
	if withRole {
		err = row.Scan(
			&j.ID, &j.UserID, &j.UserRole, &j.Name, &j.Mode, &j.PersonalRound, &j.WatchPolicy, &j.FallbackOnConflict,
			&j.FireAt, &j.LeadMs, &j.WaveIntervalMs, &j.MaxWaves, &j.MaxConcurrentGroups, &j.WatchIntervalMs,
			&j.Status, &j.RunID, &j.DispatchedAt, &j.LastEngineSeq, &j.Archived, &j.LastError, &j.Version, &j.CreatedAt, &j.UpdatedAt,
		)
	} else {
		err = row.Scan(
			&j.ID, &j.UserID, &j.Name, &j.Mode, &j.PersonalRound, &j.WatchPolicy, &j.FallbackOnConflict,
			&j.FireAt, &j.LeadMs, &j.WaveIntervalMs, &j.MaxWaves, &j.MaxConcurrentGroups, &j.WatchIntervalMs,
			&j.Status, &j.RunID, &j.DispatchedAt, &j.LastEngineSeq, &j.Archived, &j.LastError, &j.Version, &j.CreatedAt, &j.UpdatedAt,
		)
	}
	return j, err
}

func (s *Store) GetJob(ctx context.Context, userID, jobID string) (*store.Job, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	j, err := scanJob(tx.QueryRow(ctx, `
		SELECT id, user_id, name, mode, personal_round, watch_policy, fallback_on_conflict,
		       fire_at, lead_ms, wave_interval_ms, max_waves, max_concurrent_groups, watch_interval_ms,
		       status, run_id, dispatched_at, last_engine_seq, archived, last_error, version, created_at, updated_at
		FROM jobs WHERE id = $1 AND user_id = $2`, jobID, userID), false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	targets, err := s.loadTargetsTx(ctx, tx, j.ID)
	if err != nil {
		return nil, err
	}
	j.Targets = targets
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &j, nil
}

func (s *Store) ListJobsByUser(ctx context.Context, userID string, includeArchived bool) ([]store.Job, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	query := `
		SELECT id, user_id, name, mode, personal_round, watch_policy, fallback_on_conflict,
		       fire_at, lead_ms, wave_interval_ms, max_waves, max_concurrent_groups, watch_interval_ms,
		       status, run_id, dispatched_at, last_engine_seq, archived, last_error, version, created_at, updated_at
		FROM jobs WHERE user_id = $1`
	if !includeArchived {
		query += ` AND archived = FALSE AND status <> 'archived'`
	}
	query += ` ORDER BY created_at DESC`

	rows, err := tx.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	jobs := []store.Job{}
	for rows.Next() {
		j, err := scanJob(rows, false)
		if err != nil {
			rows.Close()
			return nil, err
		}
		jobs = append(jobs, j)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range jobs {
		targets, err := s.loadTargetsTx(ctx, tx, jobs[i].ID)
		if err != nil {
			return nil, err
		}
		jobs[i].Targets = targets
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return jobs, nil
}

func (s *Store) ListArmedJobs(ctx context.Context) ([]store.Job, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT j.id, j.user_id, u.role, j.name, j.mode, j.personal_round, j.watch_policy, j.fallback_on_conflict,
		       j.fire_at, j.lead_ms, j.wave_interval_ms, j.max_waves, j.max_concurrent_groups, j.watch_interval_ms,
		       j.status, j.run_id, j.dispatched_at, j.last_engine_seq, j.archived, j.last_error, j.version, j.created_at, j.updated_at
		FROM jobs j
		JOIN users u ON u.id = j.user_id
		WHERE j.status = 'armed' AND j.archived = FALSE AND u.disabled = FALSE
		ORDER BY CASE WHEN u.role = 'admin' THEN 0 ELSE 1 END, j.fire_at ASC`)
	if err != nil {
		return nil, err
	}
	jobs := []store.Job{}
	for rows.Next() {
		j, err := scanJob(rows, true)
		if err != nil {
			rows.Close()
			return nil, err
		}
		jobs = append(jobs, j)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range jobs {
		targets, err := s.loadTargetsTx(ctx, tx, jobs[i].ID)
		if err != nil {
			return nil, err
		}
		jobs[i].Targets = targets
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return jobs, nil
}

func (s *Store) ArmDraft(ctx context.Context, userID, jobID string, expectedFireAt, nowMs int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE jobs
		SET status = 'armed', version = version + 1, updated_at = $1
		WHERE id = $2 AND user_id = $3 AND status = 'draft'
		  AND (mode <> 'scheduled' OR fire_at = $4)
		  AND dispatched_at = 0
		  AND EXISTS (SELECT 1 FROM job_targets WHERE job_id = jobs.id AND status = 'pending')
		  AND NOT EXISTS (SELECT 1 FROM attempts WHERE job_id = jobs.id)`,
		nowMs, jobID, userID, expectedFireAt,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) DisarmPending(ctx context.Context, userID, jobID string, nowMs int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE jobs
		SET status = 'draft', version = version + 1, updated_at = $1
		WHERE id = $2 AND user_id = $3 AND status = 'armed'`,
		nowMs, jobID, userID,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) ClaimScheduled(ctx context.Context, jobID, runID string, nowMs int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		WITH target AS (
			SELECT id FROM jobs
			WHERE id = $1 AND status = 'armed' AND mode = 'scheduled'
			  AND dispatched_at = 0
			  AND EXISTS (SELECT 1 FROM job_targets WHERE job_id = jobs.id AND status = 'pending')
			  AND NOT EXISTS (SELECT 1 FROM attempts WHERE job_id = jobs.id)
			FOR UPDATE SKIP LOCKED
		)
		UPDATE jobs j
		SET status = 'running_preflight', run_id = $2, last_error = '', version = version + 1, updated_at = $3
		FROM target t
		WHERE j.id = t.id`,
		jobID, runID, nowMs,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) ClaimWatch(ctx context.Context, jobID, runID string, nowMs int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		WITH target AS (
			SELECT id FROM jobs
			WHERE id = $1 AND status = 'armed' AND mode = 'watch'
			  AND dispatched_at = 0
			  AND EXISTS (SELECT 1 FROM job_targets WHERE job_id = jobs.id AND status = 'pending')
			FOR UPDATE SKIP LOCKED
		)
		UPDATE jobs j
		SET status = 'running_preflight', run_id = $2, last_error = '', last_engine_seq = 0, version = version + 1, updated_at = $3
		FROM target t
		WHERE j.id = t.id`,
		jobID, runID, nowMs,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) ClaimImmediate(ctx context.Context, userID, jobID, runID string, nowMs int64) (*store.Job, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE jobs
		SET status = 'running_preflight', run_id = $1, last_error = '', version = version + 1, updated_at = $2
		WHERE id = $3 AND user_id = $4
		  AND status IN ('draft', 'failed', 'armed')
		  AND (status <> 'armed' OR mode <> 'scheduled')
		  AND dispatched_at = 0
		  AND EXISTS (SELECT 1 FROM job_targets WHERE job_id = jobs.id AND status = 'pending')
		  AND NOT EXISTS (SELECT 1 FROM attempts WHERE job_id = jobs.id)`,
		runID, nowMs, jobID, userID,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, store.ErrConflict
	}
	j, err := scanJob(tx.QueryRow(ctx, `
		SELECT id, user_id, name, mode, personal_round, watch_policy, fallback_on_conflict,
		       fire_at, lead_ms, wave_interval_ms, max_waves, max_concurrent_groups, watch_interval_ms,
		       status, run_id, dispatched_at, last_engine_seq, archived, last_error, version, created_at, updated_at
		FROM jobs WHERE id = $1`, jobID), false)
	if err != nil {
		return nil, err
	}
	targets, err := s.loadTargetsTx(ctx, tx, j.ID)
	if err != nil {
		return nil, err
	}
	j.Targets = targets
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &j, nil
}

func (s *Store) MarkDispatched(ctx context.Context, jobID, runID string, nowMs int64) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE jobs
		SET status = 'running_dispatched', dispatched_at = $1, version = version + 1, updated_at = $1
		WHERE id = $2 AND run_id = $3 AND status = 'running_preflight' AND dispatched_at = 0`,
		nowMs, jobID, runID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return store.ErrConflict
	}
	return nil
}

func (s *Store) RecordAttemptAndTransition(ctx context.Context, a store.Attempt, markGroupFilled bool, lastSeq uint64, nowMs int64) (bool, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		INSERT INTO attempts (
			job_id, run_id, engine_seq, target_id, group_key, class_id,
			wave, status_code, success, outcome, message, latency_us, requested_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		ON CONFLICT (job_id, run_id, engine_seq) DO NOTHING`,
		a.JobID, a.RunID, a.EngineSeq, a.TargetID, a.GroupKey, a.ClassID,
		a.Wave, a.StatusCode, a.Success, a.Outcome, a.Message, a.LatencyUs, a.RequestedAt,
	)
	if err != nil {
		return false, err
	}
	inserted := tag.RowsAffected() == 1
	if inserted {
		switch {
		case markGroupFilled:
			if _, err := tx.Exec(ctx, `
				UPDATE job_targets SET status = 'submitted', last_error = '', updated_at = $1
				WHERE id = $2`, nowMs, a.TargetID); err != nil {
				return false, err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE job_targets SET status = 'skipped', updated_at = $1
				WHERE job_id = $2 AND group_key = $3 AND id <> $4 AND status = 'pending'`,
				nowMs, a.JobID, a.GroupKey, a.TargetID); err != nil {
				return false, err
			}
		case a.Outcome == "not_open_yet":
			// Retryable within max_waves; leave pending until FinalizeAfterEngine settles exhausted targets.
		default:
			if _, err := tx.Exec(ctx, `
				UPDATE job_targets SET status = 'failed', last_error = $1, updated_at = $2
				WHERE id = $3 AND status = 'pending'`, a.Message, nowMs, a.TargetID); err != nil {
				return false, err
			}
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE jobs SET last_engine_seq = GREATEST(last_engine_seq, $1), updated_at = $2
		WHERE id = $3 AND run_id = $4`,
		lastSeq, nowMs, a.JobID, a.RunID,
	); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return inserted, nil
}

func (s *Store) UpdateEngineCursor(ctx context.Context, jobID, runID string, lastSeq uint64, nowMs int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE jobs SET last_engine_seq = GREATEST(last_engine_seq, $1), updated_at = $2
		WHERE id = $3 AND run_id = $4`, lastSeq, nowMs, jobID, runID)
	return err
}

func (s *Store) UpdateTargetFailure(ctx context.Context, targetID, reason string, nowMs int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE job_targets SET status = 'failed', last_error = $1, updated_at = $2
		WHERE id = $3 AND status = 'pending'`, reason, nowMs, targetID)
	return err
}

func (s *Store) FinalizePreflightFailure(ctx context.Context, jobID, runID, status, reason string, nowMs int64) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var filledGroups, totalGroups int
	if err := tx.QueryRow(ctx, `
		SELECT
			COUNT(DISTINCT group_key) FILTER (WHERE status = 'submitted')::int,
			COUNT(DISTINCT group_key)::int
		FROM job_targets WHERE job_id = $1`, jobID,
	).Scan(&filledGroups, &totalGroups); err != nil {
		return err
	}
	eff := status
	if filledGroups > 0 {
		if filledGroups == totalGroups {
			eff = store.JobSucceeded
		} else {
			eff = store.JobPartial
		}
		if _, err := tx.Exec(ctx, `
			UPDATE job_targets SET status = 'failed', last_error = COALESCE(NULLIF($1, ''), '预检失败'), updated_at = $2
			WHERE job_id = $3 AND status = 'pending'`, reason, nowMs, jobID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE jobs
		SET status = $1, last_error = $2, version = version + 1, updated_at = $3
		WHERE id = $4 AND run_id = $5 AND status = 'running_preflight' AND dispatched_at = 0`,
		eff, reason, nowMs, jobID, runID,
	); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) FinalizeAfterEngine(ctx context.Context, jobID, runID, status, reason string, lastSeq uint64, markReconciling bool, nowMs int64) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Never leave exhausted targets stuck in 'pending'.
	if _, err := tx.Exec(ctx, `
		UPDATE job_targets SET status = 'failed', last_error = COALESCE(NULLIF(last_error, ''), '未完成提交'), updated_at = $1
		WHERE job_id = $2 AND status = 'pending'`, nowMs, jobID); err != nil {
		return err
	}

	var filledGroups int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(DISTINCT group_key)::int FROM job_targets WHERE job_id = $1 AND status = 'submitted'`, jobID,
	).Scan(&filledGroups); err != nil {
		return err
	}
	var totalGroups int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(DISTINCT group_key)::int FROM job_targets WHERE job_id = $1`, jobID,
	).Scan(&totalGroups); err != nil {
		return err
	}

	effective := status
	if markReconciling {
		effective = store.JobReconciling
	} else if filledGroups > 0 && filledGroups == totalGroups {
		effective = store.JobSucceeded
	} else if filledGroups > 0 {
		effective = store.JobPartial
	}

	if _, err := tx.Exec(ctx, `
		UPDATE jobs
		SET status = $1,
		    last_error = CASE WHEN $2 <> '' THEN $2 ELSE last_error END,
		    last_engine_seq = GREATEST(last_engine_seq, $3),
		    version = version + 1,
		    updated_at = $4
		WHERE id = $5 AND run_id = $6 AND status IN ('running_dispatched', 'reconciling')`,
		effective, reason, lastSeq, nowMs, jobID, runID,
	); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) CancelJob(ctx context.Context, userID, jobID, reason string, nowMs int64) (string, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var prev string
	err = tx.QueryRow(ctx, `
		SELECT status FROM jobs WHERE id = $1 AND user_id = $2 FOR UPDATE`, jobID, userID,
	).Scan(&prev)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", store.ErrNotFound
	}
	if err != nil {
		return "", err
	}

	switch prev {
	case store.JobArmed, store.JobRunningPreflight:
		var filledGroups, totalGroups int
		if err := tx.QueryRow(ctx, `
			SELECT
				COUNT(DISTINCT group_key) FILTER (WHERE status = 'submitted')::int,
				COUNT(DISTINCT group_key)::int
			FROM job_targets WHERE job_id = $1`, jobID,
		).Scan(&filledGroups, &totalGroups); err != nil {
			return "", err
		}
		nextStatus := store.JobCancelled
		if filledGroups > 0 {
			if filledGroups == totalGroups {
				nextStatus = store.JobSucceeded
			} else {
				nextStatus = store.JobPartial
			}
			if _, err := tx.Exec(ctx, `
				UPDATE job_targets SET status = 'failed', last_error = $1, updated_at = $2
				WHERE job_id = $3 AND status = 'pending'`, reason, nowMs, jobID); err != nil {
				return "", err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE jobs SET status = $1, last_error = $2, version = version + 1, updated_at = $3
			WHERE id = $4`, nextStatus, reason, nowMs, jobID); err != nil {
			return "", err
		}
	case store.JobRunningDispatched:
		// Keep running_dispatched until engine finalizes so partial fills are never masked.
		if _, err := tx.Exec(ctx, `
			UPDATE jobs SET last_error = $1, version = version + 1, updated_at = $2
			WHERE id = $3`, reason, nowMs, jobID); err != nil {
			return "", err
		}
	default:
		return prev, store.ErrConflict
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return prev, nil
}

func (s *Store) ApplyReconciliation(ctx context.Context, jobID, runID string, updates []store.ReconciliationUpdate, finalStatus string, nowMs int64) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, u := range updates {
		if u.Confirmed {
			if _, err := tx.Exec(ctx, `
				UPDATE job_targets SET status = 'submitted', reconcile_level = $1, last_error = '', updated_at = $2
				WHERE id = $3`, u.ReconcileLevel, nowMs, u.TargetID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE job_targets SET status = 'skipped', updated_at = $1
				WHERE job_id = $2 AND group_key = $3 AND id <> $4 AND status = 'pending'`,
				nowMs, jobID, u.GroupKey, u.TargetID); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `
				UPDATE job_targets SET reconcile_level = $1, updated_at = $2
				WHERE id = $3`, u.ReconcileLevel, nowMs, u.TargetID); err != nil {
				return err
			}
		}
	}

	var filledGroups, totalGroups int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(DISTINCT group_key)::int FROM job_targets WHERE job_id = $1 AND status = 'submitted'`, jobID,
	).Scan(&filledGroups); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(DISTINCT group_key)::int FROM job_targets WHERE job_id = $1`, jobID,
	).Scan(&totalGroups); err != nil {
		return err
	}

	effective := finalStatus
	if filledGroups > 0 && filledGroups == totalGroups {
		effective = store.JobSucceeded
	} else if filledGroups > 0 {
		effective = store.JobPartial
	}

	if _, err := tx.Exec(ctx, `
		UPDATE jobs SET status = $1, version = version + 1, updated_at = $2
		WHERE id = $3 AND run_id = $4 AND status IN ('reconciling', 'running_dispatched', 'failed', 'partial', 'succeeded', 'cancelled')`,
		effective, nowMs, jobID, runID,
	); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) RearmWatchJob(ctx context.Context, jobID string, nowMs int64) (bool, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Reset only unfilled groups back to pending; filled groups stay submitted forever.
	var remaining int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(DISTINCT group_key)::int
		FROM job_targets t
		WHERE t.job_id = $1
		  AND NOT EXISTS (
			SELECT 1 FROM job_targets s
			WHERE s.job_id = $1 AND s.group_key = t.group_key AND s.status = 'submitted'
		  )`, jobID).Scan(&remaining); err != nil {
		return false, err
	}
	if remaining == 0 {
		return false, nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE jobs
		SET status = 'armed', dispatched_at = 0, last_engine_seq = 0, last_error = '',
		    version = version + 1, updated_at = $1
		WHERE id = $2 AND mode = 'watch' AND watch_policy = 'continuous'
		  AND status IN ('failed', 'partial')`,
		nowMs, jobID,
	)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != 1 {
		return false, nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE job_targets t
		SET status = 'pending', reconcile_level = '', last_error = '', updated_at = $1
		WHERE t.job_id = $2
		  AND NOT EXISTS (
			SELECT 1 FROM job_targets s
			WHERE s.job_id = $2 AND s.group_key = t.group_key AND s.status = 'submitted'
		  )`, nowMs, jobID); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func (s *Store) ArchiveOrDeleteJob(ctx context.Context, userID, jobID string, nowMs int64) (string, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status, runID string
	var dispatchedAt int64
	err = tx.QueryRow(ctx, `
		SELECT status, run_id, dispatched_at FROM jobs WHERE id = $1 AND user_id = $2 FOR UPDATE`,
		jobID, userID,
	).Scan(&status, &runID, &dispatchedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", store.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if status == store.JobRunningPreflight || status == store.JobRunningDispatched || status == store.JobReconciling {
		return "", store.ErrConflict
	}
	var attemptCount, submittedCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*)::int FROM attempts WHERE job_id = $1`, jobID).Scan(&attemptCount); err != nil {
		return "", err
	}
	if err := tx.QueryRow(ctx, `SELECT COUNT(*)::int FROM job_targets WHERE job_id = $1 AND status = 'submitted'`, jobID).Scan(&submittedCount); err != nil {
		return "", err
	}
	if dispatchedAt > 0 || attemptCount > 0 || runID != "" || submittedCount > 0 || status == store.JobSucceeded || status == store.JobPartial {
		if _, err := tx.Exec(ctx, `
			UPDATE jobs SET status = 'archived', archived = TRUE, version = version + 1, updated_at = $1
			WHERE id = $2`, nowMs, jobID); err != nil {
			return "", err
		}
		return "archived", tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM jobs WHERE id = $1`, jobID); err != nil {
		return "", err
	}
	return "deleted", tx.Commit(ctx)
}

func (s *Store) RecoverPreflightOrphans(ctx context.Context, nowMs int64) (int, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Preserve already-filled groups on continuous watch jobs orphaned in preflight.
	if _, err := tx.Exec(ctx, `
		UPDATE job_targets t
		SET status = 'failed', last_error = '服务重启前预检中断，未继续提交', updated_at = $1
		FROM jobs j
		WHERE t.job_id = j.id
		  AND j.status = 'running_preflight' AND j.dispatched_at = 0
		  AND t.status = 'pending'
		  AND EXISTS (SELECT 1 FROM job_targets s WHERE s.job_id = j.id AND s.status = 'submitted')`, nowMs); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		WITH counts AS (
			SELECT job_id,
				COUNT(DISTINCT group_key) FILTER (WHERE status = 'submitted')::int AS filled,
				COUNT(DISTINCT group_key)::int AS total
			FROM job_targets
			GROUP BY job_id
		)
		UPDATE jobs j
		SET status = CASE
				WHEN COALESCE(c.filled, 0) > 0 AND c.filled = c.total THEN 'succeeded'
				WHEN COALESCE(c.filled, 0) > 0 THEN 'partial'
				ELSE 'failed'
			END,
			last_error = '服务重启前预检中断，未提交选课',
			version = j.version + 1,
			updated_at = $1
		FROM (SELECT id FROM jobs WHERE status = 'running_preflight' AND dispatched_at = 0) o
		LEFT JOIN counts c ON c.job_id = o.id
		WHERE j.id = o.id`, nowMs)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

func (s *Store) ListDispatchedOrphans(ctx context.Context) ([]store.Job, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT id, user_id, name, mode, personal_round, watch_policy, fallback_on_conflict,
		       fire_at, lead_ms, wave_interval_ms, max_waves, max_concurrent_groups, watch_interval_ms,
		       status, run_id, dispatched_at, last_engine_seq, archived, last_error, version, created_at, updated_at
		FROM jobs WHERE status IN ('running_dispatched', 'reconciling')`)
	if err != nil {
		return nil, err
	}
	out := []store.Job{}
	for rows.Next() {
		j, err := scanJob(rows, false)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, j)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		targets, err := s.loadTargetsTx(ctx, tx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Targets = targets
	}
	return out, tx.Commit(ctx)
}

func (s *Store) AddJobEvent(ctx context.Context, e store.JobEvent) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO job_events (job_id, run_id, source, stage, detail, at_ms, elapsed_us)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		e.JobID, e.RunID, e.Source, e.Stage, e.Detail, e.AtMS, e.ElapsedUS,
	)
	return err
}

func (s *Store) JobEvents(ctx context.Context, userID, jobID string) ([]store.JobEvent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT e.id, e.job_id, e.run_id, e.source, e.stage, e.detail, e.at_ms, e.elapsed_us
		FROM job_events e
		JOIN jobs j ON j.id = e.job_id
		WHERE j.user_id = $1 AND j.id = $2
		ORDER BY e.id DESC LIMIT 300`, userID, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.JobEvent{}
	for rows.Next() {
		var e store.JobEvent
		if err := rows.Scan(&e.ID, &e.JobID, &e.RunID, &e.Source, &e.Stage, &e.Detail, &e.AtMS, &e.ElapsedUS); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) ListAttempts(ctx context.Context, userID, jobID string) ([]store.Attempt, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.job_id, a.run_id, a.engine_seq, a.target_id, a.group_key, a.class_id,
		       a.wave, a.status_code, a.success, a.outcome, a.message, a.latency_us, a.requested_at
		FROM attempts a
		JOIN jobs j ON j.id = a.job_id
		WHERE j.user_id = $1 AND j.id = $2
		ORDER BY a.id DESC LIMIT 200`, userID, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.Attempt{}
	for rows.Next() {
		var a store.Attempt
		if err := rows.Scan(&a.ID, &a.JobID, &a.RunID, &a.EngineSeq, &a.TargetID, &a.GroupKey, &a.ClassID,
			&a.Wave, &a.StatusCode, &a.Success, &a.Outcome, &a.Message, &a.LatencyUs, &a.RequestedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
