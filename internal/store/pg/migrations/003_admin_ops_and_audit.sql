-- Admin operations, dynamic wind-control settings, dual kill switches, and unified audit log

ALTER TABLE global_settings
  ADD COLUMN IF NOT EXISTS invite_required BOOLEAN DEFAULT NULL,
  ADD COLUMN IF NOT EXISTS max_armed_jobs_per_user INTEGER NOT NULL DEFAULT 8 CHECK (max_armed_jobs_per_user BETWEEN 1 AND 50),
  ADD COLUMN IF NOT EXISTS curriculum_cooldown_min INTEGER NOT NULL DEFAULT 10 CHECK (curriculum_cooldown_min BETWEEN 1 AND 120),
  ADD COLUMN IF NOT EXISTS dispatch_paused BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN IF NOT EXISTS maintenance_mode BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN IF NOT EXISTS announcement_text TEXT NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS announcement_level TEXT NOT NULL DEFAULT 'info' CHECK (announcement_level IN ('info', 'warning', 'critical')),
  ADD COLUMN IF NOT EXISTS announcement_expires_at BIGINT NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS admin_audit_logs (
  id           BIGSERIAL PRIMARY KEY,
  actor_id     TEXT NOT NULL,
  actor_name   TEXT NOT NULL,
  module       TEXT NOT NULL,
  action       TEXT NOT NULL,
  target_id    TEXT NOT NULL DEFAULT '',
  target_label TEXT NOT NULL DEFAULT '',
  reason       TEXT NOT NULL DEFAULT '',
  summary      TEXT NOT NULL DEFAULT '',
  created_at   BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_admin_audit_created ON admin_audit_logs(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_admin_audit_module ON admin_audit_logs(module, created_at DESC);
