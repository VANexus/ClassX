package pg

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"socl-x/internal/store"
)

func (s *Store) EnrollOrGetUser(
	ctx context.Context,
	studentNo, displayName, role, inviteCode string,
	inviteRequired, isAdmin bool,
	nowMs int64,
) (*store.User, string, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var u store.User
	err = tx.QueryRow(ctx, `
		SELECT id, username, display_name, role, disabled, created_at
		FROM users WHERE username = $1 FOR UPDATE`, studentNo,
	).Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.Disabled, &u.CreatedAt)

	if err == nil {
		if u.Disabled {
			return nil, "", store.ErrForbidden
		}
		if isAdmin && u.Role != "admin" {
			u.Role = "admin"
			if _, err = tx.Exec(ctx, `UPDATE users SET role='admin' WHERE id=$1`, u.ID); err != nil {
				return nil, "", err
			}
		}
		if displayName != "" && u.DisplayName != displayName {
			u.DisplayName = displayName
			if _, err = tx.Exec(ctx, `UPDATE users SET display_name=$1 WHERE id=$2`, displayName, u.ID); err != nil {
				return nil, "", err
			}
		}
		if err = tx.Commit(ctx); err != nil {
			return nil, "", err
		}
		return &u, "", nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, "", err
	}

	if inviteRequired && !isAdmin {
		if inviteCode == "" {
			return nil, "", errors.New("首次登录需要有效邀请码")
		}
		tag, err := tx.Exec(ctx, `
			UPDATE invite_codes
			SET used_count = used_count + 1
			WHERE code = $1
			  AND (max_uses = 0 OR used_count < max_uses)
			  AND (expires_at = 0 OR expires_at > $2)`, inviteCode, nowMs)
		if err != nil {
			return nil, "", err
		}
		if tag.RowsAffected() != 1 {
			return nil, "", errors.New("邀请码无效或已过期")
		}
	}

	u = store.User{
		ID:          uuid.NewString(),
		Username:    studentNo,
		DisplayName: displayName,
		Role:        role,
		Disabled:    false,
		CreatedAt:   nowMs,
	}
	if isAdmin {
		u.Role = "admin"
	} else if u.Role == "" {
		u.Role = "user"
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO users (id, username, display_name, role, disabled, created_at)
		VALUES ($1, $2, $3, $4, FALSE, $5)`,
		u.ID, u.Username, u.DisplayName, u.Role, u.CreatedAt,
	); err != nil {
		return nil, "", err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, "", err
	}
	return &u, "", nil
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*store.User, error) {
	var u store.User
	err := s.pool.QueryRow(ctx, `
		SELECT id, username, display_name, role, disabled, created_at
		FROM users WHERE id = $1`, id,
	).Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.Disabled, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	return &u, err
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (*store.User, error) {
	var u store.User
	err := s.pool.QueryRow(ctx, `
		SELECT id, username, display_name, role, disabled, created_at
		FROM users WHERE username = $1`, username,
	).Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.Disabled, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	return &u, err
}

func (s *Store) CreateSession(ctx context.Context, tokenHash, userID string, expiresAtMs, nowMs int64) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO sessions (token_hash, user_id, expires_at, created_at)
		VALUES ($1, $2, $3, $4)`, tokenHash, userID, expiresAtMs, nowMs)
	return err
}

func (s *Store) GetSessionUser(ctx context.Context, tokenHash string, nowMs int64) (*store.User, error) {
	var u store.User
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.username, u.display_name, u.role, u.disabled, u.created_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > $2 AND u.disabled = FALSE`,
		tokenHash, nowMs,
	).Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &u.Disabled, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	return &u, err
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (s *Store) ListUsersForAdmin(ctx context.Context) ([]store.AdminUserSummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.username, u.display_name, u.role, u.disabled, u.created_at,
		       COALESCE(a.status, 'disconnected'),
		       COALESCE(a.last_verified_at, 0),
		       (SELECT COUNT(*)::int FROM jobs j WHERE j.user_id = u.id AND j.status IN ('armed', 'running_preflight', 'running_dispatched')),
		       (SELECT COUNT(*)::int FROM jobs j WHERE j.user_id = u.id AND NOT j.archived),
		       (SELECT COUNT(*)::int FROM jobs j WHERE j.user_id = u.id AND j.status = 'succeeded')
		FROM users u
		LEFT JOIN jwxt_accounts a ON a.user_id = u.id
		ORDER BY u.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.AdminUserSummary{}
	for rows.Next() {
		var rec store.AdminUserSummary
		if err := rows.Scan(
			&rec.ID, &rec.Username, &rec.DisplayName, &rec.Role, &rec.Disabled, &rec.CreatedAt,
			&rec.JwxtStatus, &rec.LastVerifiedAt, &rec.ArmedJobs, &rec.TotalJobs, &rec.SucceededJobs,
		); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *Store) KickUser(ctx context.Context, userID string, nowMs int64) ([]string, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `UPDATE users SET disabled = TRUE WHERE id = $1`, userID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT id FROM jobs
		WHERE user_id = $1 AND status IN ('armed', 'running_preflight', 'running_dispatched')`, userID)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE jwxt_accounts SET version = version + 1, updated_at = $2
		WHERE user_id = $1`, userID, nowMs,
	); err != nil {
		return nil, err
	}
	// Preserve already-filled groups on continuous watch jobs when kicking a user.
	if _, err := tx.Exec(ctx, `
		UPDATE job_targets t
		SET status = 'failed', last_error = '账号已禁用', updated_at = $2
		FROM jobs j
		WHERE t.job_id = j.id
		  AND j.user_id = $1
		  AND j.status IN ('armed', 'running_preflight')
		  AND t.status = 'pending'
		  AND EXISTS (SELECT 1 FROM job_targets s WHERE s.job_id = j.id AND s.status = 'submitted')`,
		userID, nowMs,
	); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		WITH counts AS (
			SELECT job_id,
				COUNT(DISTINCT group_key) FILTER (WHERE status = 'submitted')::int AS filled,
				COUNT(DISTINCT group_key)::int AS total
			FROM job_targets
			GROUP BY job_id
		)
		UPDATE jobs j
		SET status = CASE
				WHEN j.status = 'running_dispatched' THEN j.status
				WHEN COALESCE(c.filled, 0) > 0 AND c.filled = c.total THEN 'succeeded'
				WHEN COALESCE(c.filled, 0) > 0 THEN 'partial'
				ELSE 'cancelled'
			END,
			last_error = '账号已禁用',
			version = j.version + 1,
			updated_at = $2
		FROM (
			SELECT id FROM jobs
			WHERE user_id = $1 AND status IN ('armed', 'running_preflight', 'running_dispatched')
		) o
		LEFT JOIN counts c ON c.job_id = o.id
		WHERE j.id = o.id`,
		userID, nowMs,
	); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return ids, nil
}

func (s *Store) UnbanUser(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET disabled = FALSE WHERE id = $1`, userID)
	return err
}

func (s *Store) CreateInviteCode(ctx context.Context, ic store.InviteCode) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO invite_codes (code, max_uses, used_count, expires_at, note, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		ic.Code, ic.MaxUses, ic.UsedCount, ic.ExpiresAt, ic.Note, ic.CreatedBy, ic.CreatedAt,
	)
	return err
}

func (s *Store) ListInviteCodes(ctx context.Context) ([]store.InviteCode, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT code, max_uses, used_count, expires_at, note, created_by, created_at
		FROM invite_codes ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []store.InviteCode{}
	for rows.Next() {
		var ic store.InviteCode
		if err := rows.Scan(&ic.Code, &ic.MaxUses, &ic.UsedCount, &ic.ExpiresAt, &ic.Note, &ic.CreatedBy, &ic.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ic)
	}
	return out, rows.Err()
}

func (s *Store) DeleteInviteCode(ctx context.Context, code string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM invite_codes WHERE code = $1`, code)
	return err
}

func (s *Store) UpsertJwxtAccount(ctx context.Context, acc store.JwxtAccount) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO jwxt_accounts (user_id, student_no, password_ciphertext, session_cookie_ciphertext, last_verified_at, status, last_error, version, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 1, $8)
		ON CONFLICT (user_id) DO UPDATE SET
			student_no = excluded.student_no,
			password_ciphertext = CASE
				WHEN excluded.password_ciphertext <> '' THEN excluded.password_ciphertext
				ELSE jwxt_accounts.password_ciphertext
			END,
			session_cookie_ciphertext = excluded.session_cookie_ciphertext,
			last_verified_at = excluded.last_verified_at,
			status = excluded.status,
			last_error = excluded.last_error,
			version = jwxt_accounts.version + 1,
			updated_at = excluded.updated_at`,
		acc.UserID, acc.StudentNo, acc.PasswordCiphertext, acc.SessionCookieCiphertext,
		acc.LastVerifiedAt, acc.Status, acc.LastError, acc.UpdatedAt,
	)
	return err
}

func (s *Store) GetJwxtAccount(ctx context.Context, userID string) (*store.JwxtAccount, error) {
	var a store.JwxtAccount
	err := s.pool.QueryRow(ctx, `
		SELECT user_id, student_no, password_ciphertext, session_cookie_ciphertext, last_verified_at, status, last_error, version, updated_at
		FROM jwxt_accounts WHERE user_id = $1`, userID,
	).Scan(&a.UserID, &a.StudentNo, &a.PasswordCiphertext, &a.SessionCookieCiphertext, &a.LastVerifiedAt, &a.Status, &a.LastError, &a.Version, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	return &a, err
}

func (s *Store) SaveSessionCheck(ctx context.Context, expected store.JwxtAccount, cookieCipher, status, lastErr string, verifiedAtMs int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE jwxt_accounts
		SET session_cookie_ciphertext = $1,
		    status = $2,
		    last_error = $3,
		    last_verified_at = CASE WHEN $2 = 'active' THEN $4 ELSE last_verified_at END,
		    version = version + 1,
		    updated_at = $4
		WHERE user_id = $5 AND version = $6
		  AND EXISTS (SELECT 1 FROM users WHERE id = $5 AND disabled = FALSE)`,
		cookieCipher, status, lastErr, verifiedAtMs, expected.UserID, expected.Version,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) HeartbeatUsers(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.user_id
		FROM jwxt_accounts a
		JOIN users u ON u.id = a.user_id
		WHERE u.disabled = FALSE
		  AND (a.status = 'active' OR (a.status = 'expired' AND a.password_ciphertext <> ''))
		ORDER BY a.last_verified_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) AdminRoundSessions(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.session_cookie_ciphertext
		FROM jwxt_accounts a
		JOIN users u ON u.id = a.user_id
		WHERE u.disabled = FALSE AND u.role = 'admin'
		  AND a.status = 'active' AND a.session_cookie_ciphertext <> ''
		ORDER BY a.last_verified_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
