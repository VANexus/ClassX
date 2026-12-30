-- SOCL-X PostgreSQL 17 Schema (Sole ACID Source of Truth)

CREATE TABLE IF NOT EXISTS users (
  id           TEXT PRIMARY KEY,
  username     TEXT UNIQUE NOT NULL,
  display_name TEXT NOT NULL DEFAULT '',
  role         TEXT NOT NULL CHECK (role IN ('user', 'admin')) DEFAULT 'user',
  disabled     BOOLEAN NOT NULL DEFAULT FALSE,
  created_at   BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY,
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at BIGINT NOT NULL,
  created_at BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS invite_codes (
  code       TEXT PRIMARY KEY,
  max_uses   INTEGER NOT NULL CHECK (max_uses >= 0) DEFAULT 0,
  used_count INTEGER NOT NULL CHECK (used_count >= 0) DEFAULT 0,
  expires_at BIGINT NOT NULL DEFAULT 0,
  note       TEXT NOT NULL DEFAULT '',
  created_by TEXT NOT NULL DEFAULT '',
  created_at BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS jwxt_accounts (
  user_id                   TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  student_no                TEXT NOT NULL,
  password_ciphertext       TEXT NOT NULL DEFAULT '',
  session_cookie_ciphertext TEXT NOT NULL DEFAULT '',
  last_verified_at          BIGINT NOT NULL DEFAULT 0,
  status                    TEXT NOT NULL CHECK (status IN ('disconnected', 'active', 'expired', 'rebind_required')) DEFAULT 'disconnected',
  last_error                TEXT NOT NULL DEFAULT '',
  version                   BIGINT NOT NULL DEFAULT 1,
  updated_at                BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS global_settings (
  id                    SMALLINT PRIMARY KEY CHECK (id = 1),
  selection_term        TEXT NOT NULL DEFAULT '2026-2027-2',
  round_number          INTEGER NOT NULL CHECK (round_number BETWEEN 2 AND 5) DEFAULT 4,
  auto_next             BOOLEAN NOT NULL DEFAULT FALSE,
  fire_mode             TEXT NOT NULL CHECK (fire_mode IN ('auto', 'manual')) DEFAULT 'auto',
  round_checked_at      BIGINT NOT NULL DEFAULT 0,
  round_sync_error      TEXT NOT NULL DEFAULT '',
  fire_at               BIGINT NOT NULL DEFAULT 0,
  lead_ms               BIGINT NOT NULL CHECK (lead_ms BETWEEN -500 AND 500) DEFAULT 20,
  wave_interval_ms      BIGINT NOT NULL CHECK (wave_interval_ms BETWEEN 10 AND 5000) DEFAULT 35,
  max_waves             INTEGER NOT NULL CHECK (max_waves BETWEEN 1 AND 50) DEFAULT 12,
  max_concurrent_groups INTEGER NOT NULL CHECK (max_concurrent_groups BETWEEN 1 AND 8) DEFAULT 2,
  catalog_synced_at     BIGINT NOT NULL DEFAULT 0,
  version               BIGINT NOT NULL DEFAULT 1,
  updated_at            BIGINT NOT NULL
);

INSERT INTO global_settings (id, updated_at)
VALUES (1, (EXTRACT(EPOCH FROM NOW()) * 1000)::BIGINT)
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS global_courses (
  class_id      TEXT PRIMARY KEY,
  category      TEXT NOT NULL DEFAULT '',
  endpoint      TEXT NOT NULL CHECK (endpoint IN ('bxxkOper','xxxkOper','ggxxkxkOper','bxqjhxkOper','knjxkOper')),
  course_code   TEXT NOT NULL DEFAULT '',
  course_name   TEXT NOT NULL,
  teacher       TEXT NOT NULL DEFAULT '',
  schedule_raw  TEXT NOT NULL DEFAULT '',
  room          TEXT NOT NULL DEFAULT '',
  campus        TEXT NOT NULL DEFAULT '',
  credits       TEXT NOT NULL DEFAULT '',
  credits_num   DOUBLE PRECISION NOT NULL DEFAULT 0,
  module        TEXT NOT NULL DEFAULT '',
  course_type   TEXT NOT NULL DEFAULT '',
  capacity      INTEGER NOT NULL DEFAULT 0,
  seats         INTEGER NOT NULL DEFAULT 0,
  conflict_text TEXT NOT NULL DEFAULT '',
  observed_at   BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS jobs (
  id                    TEXT PRIMARY KEY,
  user_id               TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name                  TEXT NOT NULL,
  mode                  TEXT NOT NULL CHECK (mode IN ('scheduled', 'watch')),
  personal_round        INTEGER NOT NULL CHECK (personal_round = 0 OR personal_round BETWEEN 2 AND 5) DEFAULT 0,
  watch_policy          TEXT NOT NULL CHECK (watch_policy IN ('single_shot', 'continuous')) DEFAULT 'single_shot',
  fallback_on_conflict  BOOLEAN NOT NULL DEFAULT FALSE,
  fire_at               BIGINT NOT NULL DEFAULT 0,
  lead_ms               BIGINT NOT NULL DEFAULT 20,
  wave_interval_ms      BIGINT NOT NULL DEFAULT 35,
  max_waves             INTEGER NOT NULL CHECK (max_waves BETWEEN 1 AND 50) DEFAULT 12,
  max_concurrent_groups INTEGER NOT NULL CHECK (max_concurrent_groups BETWEEN 1 AND 8) DEFAULT 2,
  watch_interval_ms     INTEGER NOT NULL CHECK (watch_interval_ms BETWEEN 500 AND 60000) DEFAULT 1500,
  status                TEXT NOT NULL CHECK (status IN (
    'draft', 'armed', 'running_preflight', 'running_dispatched', 'reconciling',
    'succeeded', 'partial', 'failed', 'cancelled', 'archived'
  )) DEFAULT 'draft',
  run_id                TEXT NOT NULL DEFAULT '',
  dispatched_at         BIGINT NOT NULL DEFAULT 0,
  last_engine_seq       BIGINT NOT NULL DEFAULT 0,
  archived              BOOLEAN NOT NULL DEFAULT FALSE,
  last_error            TEXT NOT NULL DEFAULT '',
  version               BIGINT NOT NULL DEFAULT 1,
  created_at            BIGINT NOT NULL,
  updated_at            BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_jobs_user_created ON jobs(user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs(status);

CREATE TABLE IF NOT EXISTS job_targets (
  id              TEXT PRIMARY KEY,
  job_id          TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
  group_key       TEXT NOT NULL,
  priority        INTEGER NOT NULL DEFAULT 0,
  class_id        TEXT NOT NULL,
  endpoint        TEXT NOT NULL CHECK (endpoint IN ('bxxkOper','xxxkOper','ggxxkxkOper','bxqjhxkOper','knjxkOper')),
  course_name     TEXT NOT NULL,
  teacher         TEXT NOT NULL DEFAULT '',
  schedule_raw    TEXT NOT NULL DEFAULT '',
  status          TEXT NOT NULL CHECK (status IN ('pending', 'submitted', 'skipped', 'failed')) DEFAULT 'pending',
  reconcile_level TEXT NOT NULL CHECK (reconcile_level IN ('', 'exact_class_id', 'fallback_course_schedule', 'unconfirmed')) DEFAULT '',
  last_error      TEXT NOT NULL DEFAULT '',
  updated_at      BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_job_targets_job ON job_targets(job_id, group_key, priority);

CREATE TABLE IF NOT EXISTS attempts (
  id           BIGSERIAL PRIMARY KEY,
  job_id       TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
  run_id       TEXT NOT NULL,
  engine_seq   BIGINT NOT NULL,
  target_id    TEXT NOT NULL,
  group_key    TEXT NOT NULL,
  class_id     TEXT NOT NULL,
  wave         INTEGER NOT NULL,
  status_code  INTEGER NOT NULL,
  success      BOOLEAN NOT NULL,
  outcome      TEXT NOT NULL,
  message      TEXT NOT NULL,
  latency_us   BIGINT NOT NULL,
  requested_at BIGINT NOT NULL,
  UNIQUE (job_id, run_id, engine_seq)
);
CREATE INDEX IF NOT EXISTS idx_attempts_job ON attempts(job_id, id DESC);

CREATE TABLE IF NOT EXISTS job_events (
  id         BIGSERIAL PRIMARY KEY,
  job_id     TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
  run_id     TEXT NOT NULL,
  source     TEXT NOT NULL,
  stage      TEXT NOT NULL,
  detail     TEXT NOT NULL,
  at_ms      BIGINT NOT NULL,
  elapsed_us BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_job_events_lookup ON job_events(job_id, id DESC);

CREATE TABLE IF NOT EXISTS archive_outbox (
  id           BIGSERIAL PRIMARY KEY,
  kind         TEXT NOT NULL CHECK (kind IN ('job_dossier', 'seat_observation', 'catalog_snapshot')),
  payload      JSONB NOT NULL,
  attempts     INTEGER NOT NULL DEFAULT 0,
  available_at BIGINT NOT NULL,
  created_at   BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_archive_outbox_due ON archive_outbox(available_at, id);
