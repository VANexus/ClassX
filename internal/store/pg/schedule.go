package pg

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"socl-x/internal/store"
)

func (s *Store) GetGlobalSettings(ctx context.Context) (*store.GlobalSettings, error) {
	var gs store.GlobalSettings
	err := s.pool.QueryRow(ctx, `
		SELECT selection_term, round_number, auto_next, fire_mode, round_checked_at,
		       round_sync_error, fire_at, lead_ms, wave_interval_ms, max_waves,
		       max_concurrent_groups, catalog_synced_at,
		       invite_required, max_armed_jobs_per_user, curriculum_cooldown_min,
		       dispatch_paused, maintenance_mode,
		       announcement_text, announcement_level, announcement_expires_at,
		       version
		FROM global_settings WHERE id = 1`,
	).Scan(
		&gs.SelectionTerm, &gs.RoundNumber, &gs.AutoNext, &gs.FireMode, &gs.RoundCheckedAt,
		&gs.RoundSyncError, &gs.FireAt, &gs.LeadMs, &gs.WaveIntervalMs, &gs.MaxWaves,
		&gs.MaxConcurrentGroups, &gs.CatalogSyncedAt,
		&gs.InviteRequired, &gs.MaxArmedJobsPerUser, &gs.CurriculumCooldownMin,
		&gs.DispatchPaused, &gs.MaintenanceMode,
		&gs.AnnouncementText, &gs.AnnouncementLevel, &gs.AnnouncementExpiresAt,
		&gs.Version,
	)
	if err != nil {
		return nil, err
	}
	return &gs, nil
}

func (s *Store) SaveGlobalSettings(ctx context.Context, gs store.GlobalSettings, nowMs int64) ([]string, error) {
	if gs.RoundNumber < 2 || gs.RoundNumber > 5 {
		return nil, errors.New("轮次超出范围")
	}
	if gs.SelectionTerm == "" {
		gs.SelectionTerm = "2026-2027-2"
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var oldRound int
	var oldMode string
	var oldFireAt int64
	if err := tx.QueryRow(ctx, `
		SELECT round_number, fire_mode, fire_at FROM global_settings WHERE id = 1 FOR UPDATE`,
	).Scan(&oldRound, &oldMode, &oldFireAt); err != nil {
		return nil, err
	}

	if gs.MaxArmedJobsPerUser <= 0 {
		gs.MaxArmedJobsPerUser = 8
	}
	if gs.CurriculumCooldownMin <= 0 {
		gs.CurriculumCooldownMin = 10
	}
	if gs.AnnouncementLevel == "" {
		gs.AnnouncementLevel = "info"
	}
	if _, err := tx.Exec(ctx, `
		UPDATE global_settings SET
			selection_term = $1,
			round_number = $2,
			auto_next = $3,
			fire_mode = $4,
			round_checked_at = $5,
			round_sync_error = $6,
			fire_at = $7,
			lead_ms = $8,
			wave_interval_ms = $9,
			max_waves = $10,
			max_concurrent_groups = $11,
			catalog_synced_at = $12,
			invite_required = $13,
			max_armed_jobs_per_user = $14,
			curriculum_cooldown_min = $15,
			dispatch_paused = $16,
			maintenance_mode = $17,
			announcement_text = $18,
			announcement_level = $19,
			announcement_expires_at = $20,
			version = version + 1,
			updated_at = $21
		WHERE id = 1`,
		gs.SelectionTerm, gs.RoundNumber, gs.AutoNext, gs.FireMode, gs.RoundCheckedAt,
		gs.RoundSyncError, gs.FireAt, gs.LeadMs, gs.WaveIntervalMs, gs.MaxWaves,
		gs.MaxConcurrentGroups, gs.CatalogSyncedAt,
		gs.InviteRequired, gs.MaxArmedJobsPerUser, gs.CurriculumCooldownMin,
		gs.DispatchPaused, gs.MaintenanceMode,
		gs.AnnouncementText, gs.AnnouncementLevel, gs.AnnouncementExpiresAt,
		nowMs,
	); err != nil {
		return nil, err
	}

	changedSchedule := gs.RoundNumber != oldRound || gs.FireMode != oldMode || gs.FireAt == 0 || (oldFireAt != 0 && gs.FireAt != oldFireAt)
	var preflightToCancel []string
	if changedSchedule {
		// Disarm all global armed scheduled jobs immediately so students must re-confirm.
		if _, err := tx.Exec(ctx, `
			UPDATE jobs
			SET status = 'draft',
			    fire_at = $1,
			    lead_ms = $2,
			    wave_interval_ms = $3,
			    max_waves = $4,
			    max_concurrent_groups = $5,
			    version = version + 1,
			    updated_at = $6
			WHERE mode = 'scheduled' AND personal_round = 0 AND status IN ('draft', 'armed')`,
			gs.FireAt, gs.LeadMs, gs.WaveIntervalMs, gs.MaxWaves, gs.MaxConcurrentGroups, nowMs,
		); err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, `
			SELECT id FROM jobs
			WHERE mode = 'scheduled' AND personal_round = 0 AND status = 'running_preflight'`)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			preflightToCancel = append(preflightToCancel, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE jobs
			SET fire_at = $1,
			    lead_ms = $2,
			    wave_interval_ms = $3,
			    max_waves = $4,
			    max_concurrent_groups = $5,
			    version = version + 1,
			    updated_at = $6
			WHERE mode = 'scheduled' AND personal_round = 0 AND status IN ('draft', 'armed')`,
			gs.FireAt, gs.LeadMs, gs.WaveIntervalMs, gs.MaxWaves, gs.MaxConcurrentGroups, nowMs,
		); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return preflightToCancel, nil
}

func (s *Store) UpdateCatalogSyncedAt(ctx context.Context, nowMs int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE global_settings SET catalog_synced_at = $1, updated_at = $1 WHERE id = 1`, nowMs)
	return err
}

func (s *Store) ReplaceGlobalCourses(ctx context.Context, courses []store.Course, nowMs int64) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `DELETE FROM global_courses`); err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for _, c := range courses {
		batch.Queue(`
			INSERT INTO global_courses (
				class_id, category, endpoint, course_code, course_name, teacher,
				schedule_raw, room, campus, credits, credits_num, module, course_type,
				capacity, seats, conflict_text, observed_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
			c.ClassID, c.Category, c.Endpoint, c.CourseCode, c.CourseName, c.Teacher,
			c.ScheduleRaw, c.Room, c.Campus, c.Credits, c.CreditsNum, c.Module, c.CourseType,
			c.Capacity, c.Seats, c.ConflictText, nowMs,
		)
	}
	br := tx.SendBatch(ctx, batch)
	for range courses {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return err
		}
	}
	if err := br.Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) ListGlobalCourses(ctx context.Context) ([]store.Course, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT class_id, category, endpoint, course_code, course_name, teacher,
		       schedule_raw, room, campus, credits, credits_num, module, course_type,
		       capacity, seats, conflict_text, observed_at
		FROM global_courses ORDER BY course_name ASC, class_id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.Course{}
	for rows.Next() {
		var c store.Course
		if err := rows.Scan(
			&c.ClassID, &c.Category, &c.Endpoint, &c.CourseCode, &c.CourseName, &c.Teacher,
			&c.ScheduleRaw, &c.Room, &c.Campus, &c.Credits, &c.CreditsNum, &c.Module, &c.CourseType,
			&c.Capacity, &c.Seats, &c.ConflictText, &c.ObservedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
