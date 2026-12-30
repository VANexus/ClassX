package store

import "context"

// IdentityStore manages verified Student identities, hashed sessions, invites, and CampusSession bindings.
type IdentityStore interface {
	EnrollOrGetUser(ctx context.Context, studentNo, displayName, role, inviteCode string, inviteRequired, isAdmin bool, nowMs int64) (*User, string, error)
	GetUserByID(ctx context.Context, id string) (*User, error)
	GetUserByUsername(ctx context.Context, username string) (*User, error)
	CreateSession(ctx context.Context, tokenHash, userID string, expiresAtMs, nowMs int64) error
	GetSessionUser(ctx context.Context, tokenHash string, nowMs int64) (*User, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	ListUsersForAdmin(ctx context.Context) ([]AdminUserSummary, error)
	SetUserRole(ctx context.Context, userID, role string, nowMs int64) error
	KickUser(ctx context.Context, userID string, nowMs int64) (cancelledJobIDs []string, err error)
	UnbanUser(ctx context.Context, userID string) error

	CreateInviteCode(ctx context.Context, ic InviteCode) error
	ListInviteCodes(ctx context.Context) ([]InviteCode, error)
	DeleteInviteCode(ctx context.Context, code string) error

	UpsertJwxtAccount(ctx context.Context, acc JwxtAccount) error
	GetJwxtAccount(ctx context.Context, userID string) (*JwxtAccount, error)
	SaveSessionCheck(ctx context.Context, expected JwxtAccount, cookieCipher, status, lastErr string, verifiedAtMs int64) (updated bool, err error)
	HeartbeatUsers(ctx context.Context) ([]string, error)
	// AdminRoundSessions returns encrypted cookies ONLY for active, non-disabled administrators.
	AdminRoundSessions(ctx context.Context) ([]string, error)
}

// ScheduleStore manages GlobalSettings and propagates round changes atomically.
type ScheduleStore interface {
	GetGlobalSettings(ctx context.Context) (*GlobalSettings, error)
	// SaveGlobalSettings atomically disarms global armed jobs when the round/mode changes
	// and returns IDs of any running_preflight global jobs that must be cancelled.
	SaveGlobalSettings(ctx context.Context, gs GlobalSettings, nowMs int64) (preflightToCancel []string, err error)
	// UpdateCatalogSyncedAt atomically updates only catalog_synced_at without clobbering concurrent schedule edits.
	UpdateCatalogSyncedAt(ctx context.Context, nowMs int64) error
}

// CourseStore manages the shared global CourseCatalog.
type CourseStore interface {
	ReplaceGlobalCourses(ctx context.Context, courses []Course, nowMs int64) error
	ListGlobalCourses(ctx context.Context) ([]Course, error)
}

// JobStore owns every transactional Job state transition and dispatch fence.
type JobStore interface {
	CreateJob(ctx context.Context, j Job, targets []JobTarget, nowMs int64) error
	UpdateDraftJob(ctx context.Context, userID, jobID, name, mode, watchPolicy string, fallbackOnConflict bool, watchIntervalMs int, targets []JobTarget, nowMs int64) (*Job, error)
	GetJob(ctx context.Context, userID, jobID string) (*Job, error)
	ListJobsByUser(ctx context.Context, userID string, includeArchived bool) ([]Job, error)
	ListArmedJobs(ctx context.Context) ([]Job, error)

	ArmDraft(ctx context.Context, userID, jobID string, expectedFireAt, nowMs int64) (bool, error)
	DisarmPending(ctx context.Context, userID, jobID string, nowMs int64) (bool, error)
	ClaimScheduled(ctx context.Context, jobID, runID string, nowMs int64) (bool, error)
	ClaimWatch(ctx context.Context, jobID, runID string, nowMs int64) (bool, error)
	ClaimImmediate(ctx context.Context, userID, jobID, runID string, nowMs int64) (*Job, error)

	MarkDispatched(ctx context.Context, jobID, runID string, nowMs int64) error
	// RecordAttemptAndTransition persists Attempt + target status + sibling skips + engine cursor in ONE tx.
	RecordAttemptAndTransition(ctx context.Context, a Attempt, markGroupFilled bool, lastSeq uint64, nowMs int64) (inserted bool, err error)
	UpdateEngineCursor(ctx context.Context, jobID, runID string, lastSeq uint64, nowMs int64) error
	UpdateTargetFailure(ctx context.Context, targetID, reason string, nowMs int64) error
	FinalizePreflightFailure(ctx context.Context, jobID, runID, status, reason string, nowMs int64) error
	FinalizeAfterEngine(ctx context.Context, jobID, runID, status, reason string, lastSeq uint64, markReconciling bool, nowMs int64) error
	CancelJob(ctx context.Context, userID, jobID, reason string, nowMs int64) (prevStatus string, err error)
	ApplyReconciliation(ctx context.Context, jobID, runID string, updates []ReconciliationUpdate, finalStatus string, nowMs int64) error
	RearmWatchJob(ctx context.Context, jobID string, nowMs int64) (bool, error)

	ArchiveOrDeleteJob(ctx context.Context, userID, jobID string, nowMs int64) (action string, err error)
	RecoverPreflightOrphans(ctx context.Context, nowMs int64) (recovered int, err error)
	ListDispatchedOrphans(ctx context.Context) ([]Job, error)

	AddJobEvent(ctx context.Context, e JobEvent) error
	JobEvents(ctx context.Context, userID, jobID string) ([]JobEvent, error)
	ListAttempts(ctx context.Context, userID, jobID string) ([]Attempt, error)

	CountActiveArmedJobsByUser(ctx context.Context, userID string) (int, error)
	ListAllJobsForAdmin(ctx context.Context, f AdminJobFilter) ([]AdminJobSummary, int, error)
	GetJobForAdmin(ctx context.Context, jobID string) (*AdminJobSummary, []Attempt, []JobEvent, error)
	AdminForceCancelJob(ctx context.Context, jobID, reason string, nowMs int64) (userID, prevStatus string, err error)
	AdminDisarmGlobalArmedJobs(ctx context.Context, reason string, nowMs int64) (affected int, preflightIDs []string, err error)
}

// AdminAuditStore manages unified admin observability & immutable audit trails.
type AdminAuditStore interface {
	GetAdminOverviewStats(ctx context.Context) (*AdminOverviewStats, error)
	InsertAdminAudit(ctx context.Context, log AdminAuditLog) error
	ListAdminAudit(ctx context.Context, f AdminAuditFilter) ([]AdminAuditLog, int, error)
}

// OutboxStore handles the PostgreSQL transactional outbox feeding MongoDB asynchronously.
type OutboxStore interface {
	EnqueueOutbox(ctx context.Context, kind string, payload []byte, nowMs int64) error
	ClaimOutboxBatch(ctx context.Context, limit int, nowMs int64) ([]OutboxEntry, error)
	CompleteOutbox(ctx context.Context, id int64) error
	RetryOutbox(ctx context.Context, id int64, nextAvailableMs int64) error
}

// AcademicPrefsStore persists user curriculum & recommender preferences.
type AcademicPrefsStore interface {
	GetAcademicPrefs(ctx context.Context, userID string) (*AcademicPrefs, error)
	UpsertAcademicPrefs(ctx context.Context, prefs AcademicPrefs) error
}

// Store bundles all persistence ports.
type Store interface {
	IdentityStore
	ScheduleStore
	CourseStore
	JobStore
	OutboxStore
	AcademicPrefsStore
	AdminAuditStore
	Ping(ctx context.Context) error
	Close()
}
