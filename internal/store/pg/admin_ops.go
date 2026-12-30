package pg

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"socl-x/internal/store"
)

func (s *Store) SetUserRole(ctx context.Context, userID, role string, _ int64) error {
	if role != "user" && role != "admin" {
		return errors.New("无效的用户角色")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curRole string
	var disabled bool
	if err := tx.QueryRow(ctx, `SELECT role, disabled FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&curRole, &disabled); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return store.ErrNotFound
		}
		return err
	}
	if curRole == "admin" && role == "user" && !disabled {
		var activeAdmins int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*)::int FROM users WHERE role = 'admin' AND NOT disabled`).Scan(&activeAdmins); err != nil {
			return err
		}
		if activeAdmins <= 1 {
			return errors.New("至少保留一名启用状态的管理员")
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET role = $2 WHERE id = $1`, userID, role); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) CountActiveArmedJobsByUser(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM jobs
		WHERE user_id = $1 AND status IN ('armed', 'running_preflight', 'running_dispatched')`,
		userID,
	).Scan(&n)
	return n, err
}

func (s *Store) ListAllJobsForAdmin(ctx context.Context, f store.AdminJobFilter) ([]store.AdminJobSummary, int, error) {
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	conds := []string{"1=1"}
	args := []any{}
	idx := 1
	if !f.IncludeArchived {
		conds = append(conds, "j.archived = FALSE")
	}
	if f.Status != "" {
		conds = append(conds, fmt.Sprintf("j.status = $%d", idx))
		args = append(args, f.Status)
		idx++
	}
	if f.Mode != "" {
		conds = append(conds, fmt.Sprintf("j.mode = $%d", idx))
		args = append(args, f.Mode)
		idx++
	}
	if q := strings.TrimSpace(f.Username); q != "" {
		conds = append(conds, fmt.Sprintf("(u.username ILIKE $%d OR u.display_name ILIKE $%d OR j.name ILIKE $%d)", idx, idx, idx))
		args = append(args, "%"+q+"%")
		idx++
	}
	where := strings.Join(conds, " AND ")

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM jobs j JOIN users u ON u.id = j.user_id WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, limit, offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT j.id, j.user_id, u.username, u.display_name, j.name, j.mode, j.personal_round,
		       j.watch_policy, j.fallback_on_conflict, j.fire_at, j.lead_ms, j.wave_interval_ms,
		       j.max_waves, j.max_concurrent_groups, j.watch_interval_ms, j.status, j.run_id,
		       j.dispatched_at, j.last_engine_seq, j.archived, j.last_error, j.version,
		       j.created_at, j.updated_at
		FROM jobs j
		JOIN users u ON u.id = j.user_id
		WHERE %s
		ORDER BY j.updated_at DESC
		LIMIT $%d OFFSET $%d`, where, idx, idx+1), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []store.AdminJobSummary{}
	for rows.Next() {
		var rec store.AdminJobSummary
		if err := rows.Scan(
			&rec.ID, &rec.UserID, &rec.Username, &rec.DisplayName, &rec.Name, &rec.Mode, &rec.PersonalRound,
			&rec.WatchPolicy, &rec.FallbackOnConflict, &rec.FireAt, &rec.LeadMs, &rec.WaveIntervalMs,
			&rec.MaxWaves, &rec.MaxConcurrentGroups, &rec.WatchIntervalMs, &rec.Status, &rec.RunID,
			&rec.DispatchedAt, &rec.LastEngineSeq, &rec.Archived, &rec.LastError, &rec.Version,
			&rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(out) > 0 {
		tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		if err == nil {
			defer func() { _ = tx.Rollback(ctx) }()
			for i := range out {
				if targets, e := s.loadTargetsTx(ctx, tx, out[i].ID); e == nil {
					out[i].Targets = targets
				}
			}
		}
	}
	return out, total, nil
}

func (s *Store) GetJobForAdmin(ctx context.Context, jobID string) (*store.AdminJobSummary, []store.Attempt, []store.JobEvent, error) {
	var rec store.AdminJobSummary
	err := s.pool.QueryRow(ctx, `
		SELECT j.id, j.user_id, u.username, u.display_name, j.name, j.mode, j.personal_round,
		       j.watch_policy, j.fallback_on_conflict, j.fire_at, j.lead_ms, j.wave_interval_ms,
		       j.max_waves, j.max_concurrent_groups, j.watch_interval_ms, j.status, j.run_id,
		       j.dispatched_at, j.last_engine_seq, j.archived, j.last_error, j.version,
		       j.created_at, j.updated_at
		FROM jobs j
		JOIN users u ON u.id = j.user_id
		WHERE j.id = $1`, jobID).Scan(
		&rec.ID, &rec.UserID, &rec.Username, &rec.DisplayName, &rec.Name, &rec.Mode, &rec.PersonalRound,
		&rec.WatchPolicy, &rec.FallbackOnConflict, &rec.FireAt, &rec.LeadMs, &rec.WaveIntervalMs,
		&rec.MaxWaves, &rec.MaxConcurrentGroups, &rec.WatchIntervalMs, &rec.Status, &rec.RunID,
		&rec.DispatchedAt, &rec.LastEngineSeq, &rec.Archived, &rec.LastError, &rec.Version,
		&rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, nil, store.ErrNotFound
		}
		return nil, nil, nil, err
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err == nil {
		defer func() { _ = tx.Rollback(ctx) }()
		if targets, e := s.loadTargetsTx(ctx, tx, rec.ID); e == nil {
			rec.Targets = targets
		}
	}
	attempts, _ := s.ListAttempts(ctx, rec.UserID, rec.ID)
	events, _ := s.JobEvents(ctx, rec.UserID, rec.ID)
	return &rec, attempts, events, nil
}

func (s *Store) AdminForceCancelJob(ctx context.Context, jobID, reason string, nowMs int64) (string, string, error) {
	var userID, status string
	if err := s.pool.QueryRow(ctx, `SELECT user_id, status FROM jobs WHERE id = $1`, jobID).Scan(&userID, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", store.ErrNotFound
		}
		return "", "", err
	}
	prev, err := s.CancelJob(ctx, userID, jobID, reason, nowMs)
	return userID, prev, err
}

func (s *Store) AdminDisarmGlobalArmedJobs(ctx context.Context, reason string, nowMs int64) (int, []string, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE jobs
		SET status = 'draft', last_error = $1, version = version + 1, updated_at = $2
		WHERE status = 'armed'`, reason, nowMs)
	if err != nil {
		return 0, nil, err
	}

	rows, err := tx.Query(ctx, `SELECT id FROM jobs WHERE status = 'running_preflight'`)
	if err != nil {
		return 0, nil, err
	}
	var preflightIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, nil, err
		}
		preflightIDs = append(preflightIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, nil, err
	}
	return int(tag.RowsAffected()), preflightIDs, nil
}

func (s *Store) GetAdminOverviewStats(ctx context.Context) (*store.AdminOverviewStats, error) {
	stats := &store.AdminOverviewStats{JobsByStatus: map[string]int{}}
	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int,
		       COUNT(*) FILTER (WHERE NOT disabled)::int,
		       COUNT(*) FILTER (WHERE disabled)::int,
		       COUNT(*) FILTER (WHERE role = 'admin' AND NOT disabled)::int
		FROM users`).Scan(&stats.TotalUsers, &stats.ActiveUsers, &stats.DisabledUsers, &stats.AdminUsers)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM jwxt_accounts WHERE status = 'active'`).Scan(&stats.ConnectedJwxt)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM global_courses`).Scan(&stats.CatalogCourses)
	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int,
		       COUNT(*) FILTER (WHERE (max_uses = 0 OR used_count < max_uses) AND (expires_at = 0 OR expires_at > (EXTRACT(EPOCH FROM NOW()) * 1000)::BIGINT))::int
		FROM invite_codes`).Scan(&stats.TotalInvites, &stats.ActiveInvites)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM admin_audit_logs`).Scan(&stats.TotalAuditLogs)

	rows, err := s.pool.Query(ctx, `SELECT status, COUNT(*)::int FROM jobs GROUP BY status`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var st string
			var cnt int
			if err := rows.Scan(&st, &cnt); err == nil {
				stats.JobsByStatus[st] = cnt
				stats.TotalJobs += cnt
			}
		}
	}
	return stats, nil
}

func (s *Store) InsertAdminAudit(ctx context.Context, log store.AdminAuditLog) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO admin_audit_logs (actor_id, actor_name, module, action, target_id, target_label, reason, summary, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		log.ActorID, log.ActorName, log.Module, log.Action, log.TargetID, log.TargetLabel, log.Reason, log.Summary, log.CreatedAt,
	)
	return err
}

func (s *Store) ListAdminAudit(ctx context.Context, f store.AdminAuditFilter) ([]store.AdminAuditLog, int, error) {
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	conds := []string{"1=1"}
	args := []any{}
	idx := 1
	if f.Module != "" {
		conds = append(conds, fmt.Sprintf("module = $%d", idx))
		args = append(args, f.Module)
		idx++
	}
	if a := strings.TrimSpace(f.Actor); a != "" {
		conds = append(conds, fmt.Sprintf("(actor_name ILIKE $%d OR actor_id ILIKE $%d)", idx, idx))
		args = append(args, "%"+a+"%")
		idx++
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		conds = append(conds, fmt.Sprintf("(action ILIKE $%d OR target_label ILIKE $%d OR reason ILIKE $%d OR summary ILIKE $%d)", idx, idx, idx, idx))
		args = append(args, "%"+q+"%")
		idx++
	}
	where := strings.Join(conds, " AND ")

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM admin_audit_logs WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT id, actor_id, actor_name, module, action, target_id, target_label, reason, summary, created_at
		FROM admin_audit_logs
		WHERE %s
		ORDER BY created_at DESC, id DESC
		LIMIT $%d OFFSET $%d`, where, idx, idx+1), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []store.AdminAuditLog{}
	for rows.Next() {
		var l store.AdminAuditLog
		if err := rows.Scan(&l.ID, &l.ActorID, &l.ActorName, &l.Module, &l.Action, &l.TargetID, &l.TargetLabel, &l.Reason, &l.Summary, &l.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, l)
	}
	return out, total, rows.Err()
}
