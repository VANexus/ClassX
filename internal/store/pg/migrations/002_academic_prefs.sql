-- User academic & smart course recommender preferences

CREATE TABLE IF NOT EXISTS user_academic_prefs (
  user_id                TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  current_semester       INTEGER NOT NULL DEFAULT 0,
  campus                 TEXT NOT NULL DEFAULT '',
  target_credits         DOUBLE PRECISION NOT NULL DEFAULT 6,
  no_early_morning       BOOLEAN NOT NULL DEFAULT TRUE,
  avoid_black            BOOLEAN NOT NULL DEFAULT TRUE,
  prefer_compact         BOOLEAN NOT NULL DEFAULT TRUE,
  include_full_for_watch BOOLEAN NOT NULL DEFAULT FALSE,
  minor_active           BOOLEAN NOT NULL DEFAULT FALSE,
  strategy               TEXT NOT NULL CHECK (strategy IN ('gap_first', 'reputation_first', 'compact_no_morning')) DEFAULT 'gap_first',
  updated_at             BIGINT NOT NULL
);
