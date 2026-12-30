package pg

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"socl-x/internal/store"
)

func (s *Store) GetAcademicPrefs(ctx context.Context, userID string) (*store.AcademicPrefs, error) {
	var p store.AcademicPrefs
	err := s.pool.QueryRow(ctx, `
		SELECT user_id, current_semester, campus, target_credits,
		       no_early_morning, avoid_black, prefer_compact,
		       include_full_for_watch, minor_active, strategy, updated_at
		FROM user_academic_prefs
		WHERE user_id = $1
	`, userID).Scan(
		&p.UserID, &p.CurrentSemester, &p.Campus, &p.TargetCredits,
		&p.NoEarlyMorning, &p.AvoidBlack, &p.PreferCompact,
		&p.IncludeFullForWatch, &p.MinorActive, &p.Strategy, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) UpsertAcademicPrefs(ctx context.Context, p store.AcademicPrefs) error {
	if p.Strategy == "" {
		p.Strategy = "gap_first"
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_academic_prefs (
			user_id, current_semester, campus, target_credits,
			no_early_morning, avoid_black, prefer_compact,
			include_full_for_watch, minor_active, strategy, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (user_id) DO UPDATE SET
			current_semester = EXCLUDED.current_semester,
			campus = EXCLUDED.campus,
			target_credits = EXCLUDED.target_credits,
			no_early_morning = EXCLUDED.no_early_morning,
			avoid_black = EXCLUDED.avoid_black,
			prefer_compact = EXCLUDED.prefer_compact,
			include_full_for_watch = EXCLUDED.include_full_for_watch,
			minor_active = EXCLUDED.minor_active,
			strategy = EXCLUDED.strategy,
			updated_at = EXCLUDED.updated_at
	`, p.UserID, p.CurrentSemester, p.Campus, p.TargetCredits,
		p.NoEarlyMorning, p.AvoidBlack, p.PreferCompact,
		p.IncludeFullForWatch, p.MinorActive, p.Strategy, p.UpdatedAt)
	return err
}
