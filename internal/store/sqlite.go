package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	db *sql.DB
}

func Open(dsn string) (*Store, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA foreign_keys=ON;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec %s: %w", p, err)
		}
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS users (
	id TEXT PRIMARY KEY,
	username TEXT UNIQUE NOT NULL,
	display_name TEXT NOT NULL DEFAULT '',
	password_hash TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'user',
	disabled INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
	token TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	expires_at INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS invite_codes (
	code TEXT PRIMARY KEY,
	max_uses INTEGER NOT NULL DEFAULT 0,
	used_count INTEGER NOT NULL DEFAULT 0,
	expires_at INTEGER NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	created_by TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS jwxt_accounts (
	user_id TEXT PRIMARY KEY,
	student_no TEXT NOT NULL DEFAULT '',
	password_ciphertext TEXT NOT NULL DEFAULT '',
	session_cookie_ciphertext TEXT NOT NULL DEFAULT '',
	jx0502zbid TEXT NOT NULL DEFAULT '2D46B2F1EB5343FF8D0F9BFA7BBD64AD',
	last_verified_at INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'disconnected',
	last_error TEXT NOT NULL DEFAULT '',
	updated_at INTEGER NOT NULL,
	FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS courses (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	category TEXT NOT NULL DEFAULT '',
	endpoint TEXT NOT NULL DEFAULT 'bxxkOper',
	course_code TEXT NOT NULL DEFAULT '',
	course_name TEXT NOT NULL,
	teacher TEXT NOT NULL DEFAULT '',
	schedule_raw TEXT NOT NULL DEFAULT '',
	room TEXT NOT NULL DEFAULT '',
	capacity INTEGER NOT NULL DEFAULT 0,
	seats INTEGER NOT NULL DEFAULT 0,
	conflict_text TEXT NOT NULL DEFAULT '',
	class_id TEXT NOT NULL,
	observed_at INTEGER NOT NULL,
	UNIQUE(user_id, class_id),
	FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS system_settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL,
	updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS global_courses (
	class_id TEXT PRIMARY KEY,
	category TEXT NOT NULL DEFAULT '',
	endpoint TEXT NOT NULL DEFAULT 'bxxkOper',
	course_code TEXT NOT NULL DEFAULT '',
	course_name TEXT NOT NULL,
	teacher TEXT NOT NULL DEFAULT '',
	schedule_raw TEXT NOT NULL DEFAULT '',
	room TEXT NOT NULL DEFAULT '',
	campus TEXT NOT NULL DEFAULT '',
	credits TEXT NOT NULL DEFAULT '',
	module TEXT NOT NULL DEFAULT '',
	course_type TEXT NOT NULL DEFAULT '',
	capacity INTEGER NOT NULL DEFAULT 0,
	seats INTEGER NOT NULL DEFAULT 0,
	conflict_text TEXT NOT NULL DEFAULT '',
	observed_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS course_observations (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id TEXT NOT NULL,
	class_id TEXT NOT NULL,
	seats INTEGER NOT NULL,
	observed_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS jobs (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	name TEXT NOT NULL,
	mode TEXT NOT NULL CHECK(mode IN ('scheduled', 'watch')),
	fire_at INTEGER NOT NULL,
	lead_ms INTEGER NOT NULL DEFAULT 20,
	wave_interval_ms INTEGER NOT NULL DEFAULT 35,
	max_waves INTEGER NOT NULL DEFAULT 12,
	max_concurrent_groups INTEGER NOT NULL DEFAULT 2,
	watch_interval_ms INTEGER NOT NULL DEFAULT 1500,
	status TEXT NOT NULL DEFAULT 'draft',
	last_error TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS job_targets (
	id TEXT PRIMARY KEY,
	job_id TEXT NOT NULL,
	group_key TEXT NOT NULL,
	priority INTEGER NOT NULL DEFAULT 0,
	class_id TEXT NOT NULL,
	endpoint TEXT NOT NULL,
	course_name TEXT NOT NULL,
	teacher TEXT NOT NULL DEFAULT '',
	schedule_raw TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'pending',
	last_error TEXT NOT NULL DEFAULT '',
	updated_at INTEGER NOT NULL,
	FOREIGN KEY(job_id) REFERENCES jobs(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS job_events (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 job_id TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
 run_id TEXT NOT NULL, source TEXT NOT NULL, stage TEXT NOT NULL,
 detail TEXT NOT NULL, at_ms INTEGER NOT NULL, elapsed_us INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS job_events_lookup ON job_events(job_id,id);
CREATE TABLE IF NOT EXISTS attempts (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	job_id TEXT NOT NULL,
	target_id TEXT NOT NULL,
	group_key TEXT NOT NULL,
	class_id TEXT NOT NULL,
	wave INTEGER NOT NULL,
	status_code INTEGER NOT NULL,
	success INTEGER NOT NULL,
	outcome TEXT NOT NULL,
	message TEXT NOT NULL,
	latency_us INTEGER NOT NULL,
	requested_at INTEGER NOT NULL,
	FOREIGN KEY(job_id) REFERENCES jobs(id) ON DELETE CASCADE
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	alters := []string{
		"ALTER TABLE invite_codes ADD COLUMN expires_at INTEGER NOT NULL DEFAULT 0;",
		"ALTER TABLE invite_codes ADD COLUMN note TEXT NOT NULL DEFAULT '';",
		"ALTER TABLE invite_codes ADD COLUMN created_by TEXT NOT NULL DEFAULT '';",
		"ALTER TABLE users ADD COLUMN display_name TEXT NOT NULL DEFAULT '';",
		"ALTER TABLE users ADD COLUMN disabled INTEGER NOT NULL DEFAULT 0;",
	}
	for _, q := range alters {
		_, _ = s.db.Exec(q)
	}
	for _, column := range []string{"campus", "credits", "module", "course_type"} {
		var present bool
		if err := s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_table_info('global_courses') WHERE name=?)", column).Scan(&present); err != nil {
			return err
		}
		if !present {
			if _, err := s.db.Exec("ALTER TABLE global_courses ADD COLUMN " + column + " TEXT NOT NULL DEFAULT ''"); err != nil {
				return err
			}
		}
	}
	// A zero round follows global settings. Personal schedules can only be
	// assigned explicitly by the operator, never from the job creation payload.
	var hasRound int
	if err := s.db.QueryRow("SELECT count(*) FROM pragma_table_info('jobs') WHERE name='personal_round'").Scan(&hasRound); err != nil {
		return err
	}
	if hasRound == 0 {
		if _, err := s.db.Exec("ALTER TABLE jobs ADD COLUMN personal_round INTEGER NOT NULL DEFAULT 0 CHECK(personal_round IN (0,2,3,4,5))"); err != nil {
			return err
		}
	}
	var schemaSQL string
	if err := s.db.QueryRow("SELECT sql FROM sqlite_master WHERE type='table' AND name='jobs'").Scan(&schemaSQL); err != nil {
		return err
	}
	if strings.Contains(strings.ReplaceAll(schemaSQL, " ", ""), "personal_roundIN(0,3,4)") {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, stmt := range []string{
			"ALTER TABLE jobs RENAME COLUMN personal_round TO previous_round",
			"ALTER TABLE jobs ADD COLUMN personal_round INTEGER NOT NULL DEFAULT 0 CHECK(personal_round IN (0,2,3,4,5))",
			"UPDATE jobs SET personal_round=previous_round",
			"ALTER TABLE jobs DROP COLUMN previous_round",
		} {
			if _, err = tx.Exec(stmt); err != nil {
				return err
			}
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	}
	return s.migrateSchedule()
}

type User struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	DisplayName  string `json:"displayName"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
	Disabled     bool   `json:"disabled"`
	CreatedAt    int64  `json:"createdAt"`
}

type AdminUserSummary struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	Disabled    bool   `json:"disabled"`
	JwxtStatus  string `json:"jwxtStatus"`
	ArmedJobs   int    `json:"armedJobs"`
	CreatedAt   int64  `json:"createdAt"`
}

func (s *Store) CreateUser(ctx context.Context, u User) error {
	dis := 0
	if u.Disabled {
		dis = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO users (id, username, display_name, password_hash, role, disabled, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.Username, u.DisplayName, u.PasswordHash, u.Role, dis, u.CreatedAt,
	)
	return err
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, username, display_name, password_hash, role, disabled, created_at FROM users WHERE username = ?`, username)
	var u User
	var dis int
	if err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Role, &dis, &u.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	u.Disabled = dis == 1
	return &u, nil
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, username, display_name, password_hash, role, disabled, created_at FROM users WHERE id = ?`, id)
	var u User
	var dis int
	if err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Role, &dis, &u.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	u.Disabled = dis == 1
	return &u, nil
}

func (s *Store) CreateSession(ctx context.Context, token, userID string, expiresAt int64) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		token, userID, expiresAt, time.Now().UnixMilli(),
	)
	return err
}

func (s *Store) GetSessionUser(ctx context.Context, token string) (*User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT u.id, u.username, u.display_name, u.password_hash, u.role, u.disabled, u.created_at
		 FROM sessions s JOIN users u ON u.id = s.user_id
		 WHERE s.token = ? AND s.expires_at > ? AND u.disabled = 0`,
		token, time.Now().UnixMilli(),
	)
	var u User
	var dis int
	if err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Role, &dis, &u.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	u.Disabled = dis == 1
	return &u, nil
}

func (s *Store) ListUsersForAdmin(ctx context.Context) ([]AdminUserSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT u.id, u.username, u.display_name, u.role, u.disabled,
       COALESCE(j.status, 'disconnected'),
       (SELECT COUNT(*) FROM jobs jb WHERE jb.user_id = u.id AND jb.status IN ('armed', 'running')),
       u.created_at
FROM users u
LEFT JOIN jwxt_accounts j ON j.user_id = u.id
ORDER BY CASE WHEN u.role = 'admin' THEN 0 ELSE 1 END, u.created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminUserSummary
	for rows.Next() {
		var item AdminUserSummary
		var dis int
		if err := rows.Scan(&item.ID, &item.Username, &item.DisplayName, &item.Role, &dis, &item.JwxtStatus, &item.ArmedJobs, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Disabled = dis == 1
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) KickUser(ctx context.Context, userID string) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `UPDATE users SET disabled = 1 WHERE id = ?`, userID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM jobs WHERE user_id = ? AND status IN ('armed', 'running')`, userID)
	if err != nil {
		return nil, err
	}
	var cancelled []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		cancelled = append(cancelled, id)
	}
	rows.Close()
	if _, err := tx.ExecContext(ctx,
		`UPDATE jobs SET status = 'cancelled', last_error = '被管理员踢出', updated_at = ? WHERE user_id = ? AND status IN ('armed', 'running')`,
		time.Now().UnixMilli(), userID,
	); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return cancelled, nil
}

func (s *Store) UnbanUser(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET disabled = 0 WHERE id = ?`, userID)
	return err
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token = ?`, token)
	return err
}

type InviteCode struct {
	Code      string `json:"code"`
	MaxUses   int    `json:"maxUses"`
	UsedCount int    `json:"usedCount"`
	ExpiresAt int64  `json:"expiresAt"`
	Note      string `json:"note"`
	CreatedBy string `json:"createdBy"`
	CreatedAt int64  `json:"createdAt"`
}

func (s *Store) SetUserRole(ctx context.Context, userID, role string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET role = ? WHERE id = ?`, role, userID)
	return err
}

func (s *Store) UpdateUserDisplayName(ctx context.Context, userID, displayName string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET display_name = ? WHERE id = ?`, displayName, userID)
	return err
}

func (s *Store) CreateInviteCode(ctx context.Context, ic InviteCode) error {
	if ic.CreatedAt == 0 {
		ic.CreatedAt = time.Now().UnixMilli()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO invite_codes (code, max_uses, used_count, expires_at, note, created_by, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ic.Code, ic.MaxUses, ic.UsedCount, ic.ExpiresAt, ic.Note, ic.CreatedBy, ic.CreatedAt,
	)
	return err
}

func (s *Store) ListInviteCodes(ctx context.Context) ([]InviteCode, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT code, max_uses, used_count, expires_at, note, created_by, created_at
		 FROM invite_codes ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InviteCode
	for rows.Next() {
		var ic InviteCode
		if err := rows.Scan(&ic.Code, &ic.MaxUses, &ic.UsedCount, &ic.ExpiresAt, &ic.Note, &ic.CreatedBy, &ic.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ic)
	}
	return out, rows.Err()
}

func (s *Store) DeleteInviteCode(ctx context.Context, code string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM invite_codes WHERE code = ?`, code)
	return err
}

func (s *Store) ConsumeInviteCode(ctx context.Context, code string) (bool, error) {
	now := time.Now().UnixMilli()
	res, err := s.db.ExecContext(ctx,
		`UPDATE invite_codes SET used_count = used_count + 1
		 WHERE code = ?
		   AND (max_uses = 0 OR used_count < max_uses)
		   AND (expires_at = 0 OR expires_at > ?)`,
		code, now,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

type JwxtAccount struct {
	UserID                  string `json:"userId"`
	StudentNo               string `json:"studentNo"`
	PasswordCiphertext      string `json:"-"`
	SessionCookieCiphertext string `json:"-"`
	Jx0502zbid              string `json:"jx0502zbid"`
	LastVerifiedAt          int64  `json:"lastVerifiedAt"`
	Status                  string `json:"status"`
	LastError               string `json:"lastError"`
	UpdatedAt               int64  `json:"updatedAt"`
}

func (s *Store) UpsertJwxtAccount(ctx context.Context, acc JwxtAccount) error {
	if acc.UpdatedAt == 0 {
		acc.UpdatedAt = time.Now().UnixMilli()
	}
	if acc.Jx0502zbid == "" {
		acc.Jx0502zbid = "2D46B2F1EB5343FF8D0F9BFA7BBD64AD"
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO jwxt_accounts (user_id, student_no, password_ciphertext, session_cookie_ciphertext, jx0502zbid, last_verified_at, status, last_error, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(user_id) DO UPDATE SET
	student_no = excluded.student_no,
	password_ciphertext = CASE WHEN excluded.password_ciphertext != '' OR excluded.student_no != jwxt_accounts.student_no THEN excluded.password_ciphertext ELSE jwxt_accounts.password_ciphertext END,
	session_cookie_ciphertext = excluded.session_cookie_ciphertext,
	jx0502zbid = excluded.jx0502zbid,
	last_verified_at = excluded.last_verified_at,
	status = excluded.status,
	last_error = excluded.last_error,
	updated_at = excluded.updated_at`,
		acc.UserID, acc.StudentNo, acc.PasswordCiphertext, acc.SessionCookieCiphertext,
		acc.Jx0502zbid, acc.LastVerifiedAt, acc.Status, acc.LastError, acc.UpdatedAt,
	)
	return err
}

func (s *Store) GetJwxtAccount(ctx context.Context, userID string) (*JwxtAccount, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT user_id, student_no, password_ciphertext, session_cookie_ciphertext, jx0502zbid, last_verified_at, status, last_error, updated_at
		 FROM jwxt_accounts WHERE user_id = ?`, userID)
	var a JwxtAccount
	if err := row.Scan(&a.UserID, &a.StudentNo, &a.PasswordCiphertext, &a.SessionCookieCiphertext, &a.Jx0502zbid, &a.LastVerifiedAt, &a.Status, &a.LastError, &a.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

// Prefer the administrator's view of the shared batch list. Only fetch the
// encrypted session, and never use a disabled account.
func (s *Store) RoundSessions(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.session_cookie_ciphertext FROM jwxt_accounts a JOIN users u ON u.id=a.user_id
 WHERE u.disabled=0 AND a.status='active' AND a.session_cookie_ciphertext!=''
 ORDER BY (u.role='admin') DESC, a.last_verified_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sessions []string
	for rows.Next() {
		var cipher string
		if err := rows.Scan(&cipher); err != nil {
			return nil, err
		}
		sessions = append(sessions, cipher)
	}
	return sessions, rows.Err()
}

// Expired accounts with saved credentials remain eligible for later heartbeats.
func (s *Store) HeartbeatUsers(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.user_id FROM jwxt_accounts a JOIN users u ON a.user_id=u.id
 WHERE u.disabled=0 AND (a.status='active' OR (a.status='expired' AND a.password_ciphertext!=''))`)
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

// Never let a delayed heartbeat replace a newer login, rebind, or disable.
func (s *Store) SaveSessionCheck(ctx context.Context, previous JwxtAccount, cipher, status, message string, now int64) error {
	result, err := s.db.ExecContext(ctx, `UPDATE jwxt_accounts SET session_cookie_ciphertext=?,status=?,last_error=?,
 last_verified_at=CASE WHEN ?='active' THEN ? ELSE last_verified_at END,updated_at=?
 WHERE user_id=? AND student_no=? AND session_cookie_ciphertext=? AND password_ciphertext=? AND updated_at=?
 AND EXISTS (SELECT 1 FROM users WHERE id=? AND disabled=0)`, cipher, status, message, status, now, now,
		previous.UserID, previous.StudentNo, previous.SessionCookieCiphertext, previous.PasswordCiphertext, previous.UpdatedAt, previous.UserID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("教务账号状态已变化，请重新核验")
	}
	return nil
}

func (s *Store) UpdateJwxtStatus(ctx context.Context, userID, status, lastErr string, verifiedAt int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE jwxt_accounts SET status = ?, last_error = ?, last_verified_at = ?, updated_at = ? WHERE user_id = ?`,
		status, lastErr, verifiedAt, time.Now().UnixMilli(), userID,
	)
	return err
}

type Course struct {
	ID           string `json:"id"`
	UserID       string `json:"userId"`
	Category     string `json:"category"`
	Endpoint     string `json:"endpoint"`
	CourseCode   string `json:"courseCode"`
	CourseName   string `json:"courseName"`
	Teacher      string `json:"teacher"`
	ScheduleRaw  string `json:"scheduleRaw"`
	Room         string `json:"room"`
	Campus       string `json:"campus"`
	Credits      string `json:"credits"`
	Module       string `json:"module"`
	CourseType   string `json:"courseType"`
	Capacity     int    `json:"capacity"`
	Seats        int    `json:"seats"`
	ConflictText string `json:"conflictText"`
	ClassID      string `json:"classId"`
	ObservedAt   int64  `json:"observedAt"`
}

type GlobalSettings struct {
	RoundNumber         int    `json:"roundNumber"`
	AutoNext            bool   `json:"autoNext"`
	FireMode            string `json:"fireMode"`
	RoundCheckedAt      int64  `json:"roundCheckedAt"`
	RoundSyncError      string `json:"roundSyncError,omitempty"`
	FireAt              int64  `json:"fireAt"`
	LeadMs              int64  `json:"leadMs"`
	WaveIntervalMs      uint64 `json:"waveIntervalMs"`
	MaxWaves            int    `json:"maxWaves"`
	MaxConcurrentGroups int    `json:"maxConcurrentGroups"`
	CatalogSyncedAt     int64  `json:"catalogSyncedAt"`
}

func (s *Store) GetGlobalSettings(ctx context.Context) (*GlobalSettings, error) {
	gs := &GlobalSettings{
		RoundNumber:         4,
		FireMode:            "auto",
		LeadMs:              20,
		WaveIntervalMs:      35,
		MaxWaves:            12,
		MaxConcurrentGroups: 2,
	}
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM system_settings WHERE key = 'global'`).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), gs); err != nil {
			return nil, err
		}
	}
	if gs.RoundNumber == 0 {
		gs.RoundNumber = 4
	}
	if gs.WaveIntervalMs == 0 {
		gs.WaveIntervalMs = 35
	}
	if gs.MaxWaves == 0 {
		gs.MaxWaves = 12
	}
	if gs.MaxConcurrentGroups == 0 {
		gs.MaxConcurrentGroups = 2
	}
	return gs, nil
}

func (s *Store) SaveGlobalSettings(ctx context.Context, gs GlobalSettings) error {
	if gs.RoundNumber == 0 {
		gs.RoundNumber = 4
	}
	if gs.RoundNumber < 2 || gs.RoundNumber > 5 {
		return errors.New("轮次超出范围")
	}
	now := time.Now().UnixMilli()
	b, err := json.Marshal(gs)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Changing the designated round is never consent to enter a different one.
	var oldRound int
	err = tx.QueryRowContext(ctx, "SELECT COALESCE(NULLIF(json_extract(value,'$.roundNumber'),0),4) FROM system_settings WHERE key='global'").Scan(&oldRound)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if oldRound != 0 && gs.RoundNumber != oldRound {
		if _, err = tx.ExecContext(ctx, "UPDATE jobs SET status='draft',updated_at=? WHERE status='armed' AND mode='scheduled' AND personal_round=0", now); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO system_settings (key, value, updated_at) VALUES ('global', ?, ?)
ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		string(b), now,
	); err != nil {
		return err
	}

	// Pending schedules must never be interpreted as an overdue Unix timestamp.
	if gs.FireAt == 0 {
		if _, err = tx.ExecContext(ctx, `UPDATE jobs SET status='draft',fire_at=0,updated_at=? WHERE mode='scheduled' AND personal_round=0 AND status IN ('armed','draft') AND (fire_at!=0 OR status='armed')`, now); err != nil {
			return err
		}
	} else {
		_, err = tx.ExecContext(ctx, `
UPDATE jobs
SET fire_at = ?, lead_ms = ?, wave_interval_ms = ?, max_waves = ?, max_concurrent_groups = ?, updated_at = ?
WHERE mode = 'scheduled' AND personal_round=0 AND status IN ('draft', 'armed')`,
			gs.FireAt, gs.LeadMs, gs.WaveIntervalMs, gs.MaxWaves, gs.MaxConcurrentGroups, now,
		)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ReplaceGlobalCourses(ctx context.Context, courses []Course) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM global_courses`); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO global_courses (class_id, category, endpoint, course_code, course_name, teacher, schedule_raw, room,
	campus, credits, module, course_type, capacity, seats, conflict_text, observed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(class_id) DO UPDATE SET
	category = excluded.category,
	endpoint = excluded.endpoint,
	course_code = excluded.course_code,
	course_name = excluded.course_name,
	teacher = excluded.teacher,
	schedule_raw = excluded.schedule_raw,
	room = excluded.room,
	campus = excluded.campus,
	credits = excluded.credits,
	module = excluded.module,
	course_type = excluded.course_type,
	capacity = excluded.capacity,
	seats = excluded.seats,
	conflict_text = excluded.conflict_text,
	observed_at = excluded.observed_at`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	now := time.Now().UnixMilli()
	for _, c := range courses {
		obs := c.ObservedAt
		if obs == 0 {
			obs = now
		}
		if _, err := stmt.ExecContext(ctx,
			c.ClassID, c.Category, c.Endpoint, c.CourseCode, c.CourseName, c.Teacher,
			c.ScheduleRaw, c.Room, c.Campus, c.Credits, c.Module, c.CourseType,
			c.Capacity, c.Seats, c.ConflictText, obs,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListGlobalCourses(ctx context.Context) ([]Course, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT class_id, category, endpoint, course_code, course_name, teacher, schedule_raw, room,
	campus, credits, module, course_type, capacity, seats, conflict_text, observed_at
FROM global_courses
ORDER BY course_name ASC, seats DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Course
	for rows.Next() {
		var c Course
		if err := rows.Scan(&c.ClassID, &c.Category, &c.Endpoint, &c.CourseCode, &c.CourseName, &c.Teacher,
			&c.ScheduleRaw, &c.Room, &c.Campus, &c.Credits, &c.Module, &c.CourseType,
			&c.Capacity, &c.Seats, &c.ConflictText, &c.ObservedAt); err != nil {
			return nil, err
		}
		c.ID = c.ClassID
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) UpsertCourses(ctx context.Context, userID string, courses []Course) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO courses (id, user_id, category, endpoint, course_code, course_name, teacher, schedule_raw, room, capacity, seats, conflict_text, class_id, observed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(user_id, class_id) DO UPDATE SET
	category = excluded.category,
	endpoint = excluded.endpoint,
	course_code = excluded.course_code,
	course_name = excluded.course_name,
	teacher = excluded.teacher,
	schedule_raw = excluded.schedule_raw,
	room = excluded.room,
	capacity = excluded.capacity,
	seats = excluded.seats,
	conflict_text = excluded.conflict_text,
	observed_at = excluded.observed_at`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	now := time.Now().UnixMilli()
	for _, c := range courses {
		obs := c.ObservedAt
		if obs == 0 {
			obs = now
		}
		id := c.ID
		if id == "" {
			id = userID + ":" + c.ClassID
		}
		if _, err := stmt.ExecContext(ctx,
			id, userID, c.Category, c.Endpoint, c.CourseCode, c.CourseName, c.Teacher,
			c.ScheduleRaw, c.Room, c.Capacity, c.Seats, c.ConflictText, c.ClassID, obs,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListCourses(ctx context.Context, userID, q, category string, onlyAvailable, hideConflict bool) ([]Course, error) {
	query := `SELECT id, user_id, category, endpoint, course_code, course_name, teacher, schedule_raw, room, capacity, seats, conflict_text, class_id, observed_at
	          FROM courses WHERE user_id = ?`
	args := []any{userID}
	if q != "" {
		like := "%" + q + "%"
		query += ` AND (course_name LIKE ? OR teacher LIKE ? OR course_code LIKE ? OR class_id LIKE ?)`
		args = append(args, like, like, like, like)
	}
	if category != "" && category != "all" {
		query += ` AND category = ?`
		args = append(args, category)
	}
	if onlyAvailable {
		query += ` AND seats > 0`
	}
	if hideConflict {
		query += ` AND (conflict_text = '' OR conflict_text IS NULL)`
	}
	query += ` ORDER BY course_name ASC, seats DESC LIMIT 500`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Course
	for rows.Next() {
		var c Course
		if err := rows.Scan(&c.ID, &c.UserID, &c.Category, &c.Endpoint, &c.CourseCode, &c.CourseName, &c.Teacher, &c.ScheduleRaw, &c.Room, &c.Capacity, &c.Seats, &c.ConflictText, &c.ClassID, &c.ObservedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) RecordObservation(ctx context.Context, userID, classID string, seats int) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO course_observations (user_id, class_id, seats, observed_at) VALUES (?, ?, ?, ?)`,
		userID, classID, seats, time.Now().UnixMilli(),
	)
	return err
}

type Job struct {
	PersonalRound       int         `json:"personalRound,omitempty"`
	ID                  string      `json:"id"`
	UserID              string      `json:"userId"`
	UserRole            string      `json:"userRole,omitempty"`
	Name                string      `json:"name"`
	Mode                string      `json:"mode"`
	FireAt              int64       `json:"fireAt"`
	LeadMs              int64       `json:"leadMs"`
	WaveIntervalMs      uint64      `json:"waveIntervalMs"`
	MaxWaves            int         `json:"maxWaves"`
	MaxConcurrentGroups int         `json:"maxConcurrentGroups"`
	WatchIntervalMs     int         `json:"watchIntervalMs"`
	Status              string      `json:"status"`
	LastError           string      `json:"lastError"`
	CreatedAt           int64       `json:"createdAt"`
	UpdatedAt           int64       `json:"updatedAt"`
	Targets             []JobTarget `json:"targets,omitempty"`
}

type JobTarget struct {
	ID          string `json:"id"`
	JobID       string `json:"jobId"`
	GroupKey    string `json:"groupKey"`
	Priority    int    `json:"priority"`
	ClassID     string `json:"classId"`
	Endpoint    string `json:"endpoint"`
	CourseName  string `json:"courseName"`
	Teacher     string `json:"teacher"`
	ScheduleRaw string `json:"scheduleRaw"`
	Status      string `json:"status"`
	LastError   string `json:"lastError"`
	UpdatedAt   int64  `json:"updatedAt"`
}

type Attempt struct {
	ID          int64  `json:"id"`
	JobID       string `json:"jobId"`
	TargetID    string `json:"targetId"`
	GroupKey    string `json:"groupKey"`
	ClassID     string `json:"classId"`
	Wave        int    `json:"wave"`
	StatusCode  int    `json:"statusCode"`
	Success     bool   `json:"success"`
	Outcome     string `json:"outcome"`
	Message     string `json:"message"`
	LatencyUs   uint64 `json:"latencyUs"`
	RequestedAt int64  `json:"requestedAt"`
}

func (s *Store) CreateJob(ctx context.Context, j Job, targets []JobTarget) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().UnixMilli()
	if j.CreatedAt == 0 {
		j.CreatedAt = now
	}
	if j.UpdatedAt == 0 {
		j.UpdatedAt = now
	}
	if j.Status == "" {
		j.Status = "draft"
	}
	if j.Mode == "" {
		j.Mode = "scheduled"
	}
	_, err = tx.ExecContext(ctx, `
INSERT INTO jobs (id, user_id, name, mode, fire_at, lead_ms, wave_interval_ms, max_waves, max_concurrent_groups, watch_interval_ms, status, last_error, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.ID, j.UserID, j.Name, j.Mode, j.FireAt, j.LeadMs, j.WaveIntervalMs, j.MaxWaves,
		j.MaxConcurrentGroups, j.WatchIntervalMs, j.Status, j.LastError, j.CreatedAt, j.UpdatedAt,
	)
	if err != nil {
		return err
	}
	for _, t := range targets {
		_, err = tx.ExecContext(ctx, `
INSERT INTO job_targets (id, job_id, group_key, priority, class_id, endpoint, course_name, teacher, schedule_raw, status, last_error, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			t.ID, j.ID, t.GroupKey, t.Priority, t.ClassID, t.Endpoint, t.CourseName, t.Teacher, t.ScheduleRaw, "pending", "", now,
		)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ArmPersonalJob changes one existing draft. Both ownership and the exact
// single pending class are checked at write time. No global setting is changed.
func (s *Store) ArmPersonalJob(ctx context.Context, userID, jobID, classID, name string, round int, fireAt int64) error {
	now := time.Now().UnixMilli()
	if (round < 2 || round > 5) || fireAt <= now || name == "" {
		return errors.New("个人任务轮次、时间或名称无效")
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE jobs SET name=?, personal_round=?, fire_at=?, status='armed', updated_at=?
WHERE id=? AND user_id=? AND status='draft' AND mode='scheduled'
 AND EXISTS (SELECT 1 FROM users u JOIN jwxt_accounts a ON a.user_id=u.id
             WHERE u.id=jobs.user_id AND u.disabled=0 AND a.status='active' AND a.student_no=u.username)
 AND (SELECT COUNT(*) FROM job_targets t WHERE t.job_id=jobs.id)=1
 AND EXISTS (SELECT 1 FROM job_targets t WHERE t.job_id=jobs.id AND t.class_id=? AND t.status='pending')
 AND NOT EXISTS (SELECT 1 FROM attempts WHERE job_id=jobs.id)`, name, round, fireAt, now, jobID, userID, classID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("未找到匹配的单课程草稿或有效教务账号")
	}
	return nil
}

func (s *Store) ListJobsByUser(ctx context.Context, userID string) ([]Job, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, name, mode, personal_round, fire_at, lead_ms, wave_interval_ms, max_waves, max_concurrent_groups, watch_interval_ms, status, last_error, created_at, updated_at
		 FROM jobs WHERE user_id = ? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []Job
	for rows.Next() {
		var j Job
		if err := rows.Scan(&j.ID, &j.UserID, &j.Name, &j.Mode, &j.PersonalRound, &j.FireAt, &j.LeadMs, &j.WaveIntervalMs, &j.MaxWaves, &j.MaxConcurrentGroups, &j.WatchIntervalMs, &j.Status, &j.LastError, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range jobs {
		targets, err := s.ListJobTargets(ctx, jobs[i].ID)
		if err != nil {
			return nil, err
		}
		jobs[i].Targets = targets
	}
	return jobs, nil
}

func (s *Store) ListArmedJobs(ctx context.Context) ([]Job, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT j.id, j.user_id, u.role, j.name, j.mode, j.personal_round, j.fire_at, j.lead_ms, j.wave_interval_ms, j.max_waves, j.max_concurrent_groups, j.watch_interval_ms, j.status, j.last_error, j.created_at, j.updated_at
		 FROM jobs j
		 JOIN users u ON u.id = j.user_id
		 WHERE j.status = 'armed' AND u.disabled = 0
		 ORDER BY CASE WHEN u.role = 'admin' THEN 0 ELSE 1 END, j.fire_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []Job
	for rows.Next() {
		var j Job
		if err := rows.Scan(&j.ID, &j.UserID, &j.UserRole, &j.Name, &j.Mode, &j.PersonalRound, &j.FireAt, &j.LeadMs, &j.WaveIntervalMs, &j.MaxWaves, &j.MaxConcurrentGroups, &j.WatchIntervalMs, &j.Status, &j.LastError, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range jobs {
		targets, err := s.ListJobTargets(ctx, jobs[i].ID)
		if err != nil {
			return nil, err
		}
		jobs[i].Targets = targets
	}
	return jobs, nil
}

func (s *Store) GetJob(ctx context.Context, userID, jobID string) (*Job, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, name, mode, personal_round, fire_at, lead_ms, wave_interval_ms, max_waves, max_concurrent_groups, watch_interval_ms, status, last_error, created_at, updated_at
		 FROM jobs WHERE id = ? AND user_id = ?`, jobID, userID)
	var j Job
	if err := row.Scan(&j.ID, &j.UserID, &j.Name, &j.Mode, &j.PersonalRound, &j.FireAt, &j.LeadMs, &j.WaveIntervalMs, &j.MaxWaves, &j.MaxConcurrentGroups, &j.WatchIntervalMs, &j.Status, &j.LastError, &j.CreatedAt, &j.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	targets, err := s.ListJobTargets(ctx, j.ID)
	if err != nil {
		return nil, err
	}
	j.Targets = targets
	return &j, nil
}

func (s *Store) ListJobTargets(ctx context.Context, jobID string) ([]JobTarget, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, job_id, group_key, priority, class_id, endpoint, course_name, teacher, schedule_raw, status, last_error, updated_at
		 FROM job_targets WHERE job_id = ? ORDER BY group_key ASC, priority ASC`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []JobTarget
	for rows.Next() {
		var t JobTarget
		if err := rows.Scan(&t.ID, &t.JobID, &t.GroupKey, &t.Priority, &t.ClassID, &t.Endpoint, &t.CourseName, &t.Teacher, &t.ScheduleRaw, &t.Status, &t.LastError, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) DeleteJob(ctx context.Context, userID, jobID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM jobs WHERE id = ? AND user_id = ?`, jobID, userID)
	return err
}

func (s *Store) UpdateJobStatus(ctx context.Context, jobID, status, lastErr string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE jobs SET status = ?, last_error = ?, updated_at = ? WHERE id = ?`,
		status, lastErr, time.Now().UnixMilli(), jobID,
	)
	return err
}

func (s *Store) ClaimJob(ctx context.Context, jobID string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE jobs SET status = 'running', updated_at = ? WHERE id = ? AND status = 'armed'`,
		time.Now().UnixMilli(), jobID,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func (s *Store) UpdateTargetStatus(ctx context.Context, targetID, status, lastErr string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE job_targets SET status = ?, last_error = ?, updated_at = ? WHERE id = ?`,
		status, lastErr, time.Now().UnixMilli(), targetID,
	)
	return err
}

func (s *Store) MarkGroupSkippedExcept(ctx context.Context, jobID, groupKey, filledClassID string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE job_targets SET status = 'skipped', updated_at = ? WHERE job_id = ? AND group_key = ? AND class_id != ? AND status = 'pending'`,
		time.Now().UnixMilli(), jobID, groupKey, filledClassID,
	)
	return err
}

func (s *Store) RecordAttempt(ctx context.Context, a Attempt) error {
	okInt := 0
	if a.Success {
		okInt = 1
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO attempts (job_id, target_id, group_key, class_id, wave, status_code, success, outcome, message, latency_us, requested_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.JobID, a.TargetID, a.GroupKey, a.ClassID, a.Wave, a.StatusCode, okInt, a.Outcome, a.Message, a.LatencyUs, a.RequestedAt,
	)
	return err
}

func (s *Store) ListAttempts(ctx context.Context, jobID string) ([]Attempt, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, job_id, target_id, group_key, class_id, wave, status_code, success, outcome, message, latency_us, requested_at
		 FROM attempts WHERE job_id = ? ORDER BY id DESC LIMIT 200`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Attempt
	for rows.Next() {
		var a Attempt
		var okInt int
		if err := rows.Scan(&a.ID, &a.JobID, &a.TargetID, &a.GroupKey, &a.ClassID, &a.Wave, &a.StatusCode, &okInt, &a.Outcome, &a.Message, &a.LatencyUs, &a.RequestedAt); err != nil {
			return nil, err
		}
		a.Success = okInt == 1
		out = append(out, a)
	}
	return out, rows.Err()
}

// Old catalog refreshes persisted a synthetic 12:30 value without a source.
// Preserve explicit settings that don't match that fingerprint.
func (s *Store) migrateSchedule() error {
	var raw string
	var updated int64
	err := s.db.QueryRow("SELECT value,updated_at FROM system_settings WHERE key='global'").Scan(&raw, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var old GlobalSettings
	if err = json.Unmarshal([]byte(raw), &old); err != nil {
		return err
	}
	if old.FireMode != "" {
		return nil
	}
	gs, err := s.GetGlobalSettings(context.Background())
	if err != nil {
		return err
	}
	local := time.UnixMilli(old.FireAt).In(time.FixedZone("CST", 8*3600))
	catalogDefault := old.CatalogSyncedAt > 0 && updated/1000 == old.CatalogSyncedAt/1000 &&
		old.FireAt > old.CatalogSyncedAt && old.FireAt-old.CatalogSyncedAt <= int64(24*time.Hour/time.Millisecond) &&
		local.Hour() == 12 && local.Minute() == 30 && local.Second() == 0 && local.Nanosecond() == 0
	if old.FireAt > 0 && !catalogDefault {
		gs.FireMode = "manual"
	} else {
		gs.FireAt = 0
		gs.FireMode = "auto"
	}
	return s.SaveGlobalSettings(context.Background(), *gs)
}
