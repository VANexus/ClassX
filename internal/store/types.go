package store

import (
	"encoding/json"
	"errors"
)

var (
	ErrNotFound  = errors.New("record not found")
	ErrConflict  = errors.New("state conflict")
	ErrForbidden = errors.New("forbidden")
)

const (
	JwxtDisconnected   = "disconnected"
	JwxtActive         = "active"
	JwxtExpired        = "expired"
	JwxtRebindRequired = "rebind_required"
)

const (
	JobDraft             = "draft"
	JobArmed             = "armed"
	JobRunningPreflight  = "running_preflight"
	JobRunningDispatched = "running_dispatched"
	JobReconciling       = "reconciling"
	JobSucceeded         = "succeeded"
	JobPartial           = "partial"
	JobFailed            = "failed"
	JobCancelled         = "cancelled"
	JobArchived          = "archived"
)

const (
	TargetPending   = "pending"
	TargetSubmitted = "submitted"
	TargetSkipped   = "skipped"
	TargetFailed    = "failed"
)

const (
	ReconcileNone           = ""
	ReconcileExactClassID   = "exact_class_id"
	ReconcileFallbackCourse = "fallback_course_schedule"
	ReconcileUnconfirmed    = "unconfirmed"
)

const (
	WatchSingleShot = "single_shot"
	WatchContinuous = "continuous"
)

type User struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	Disabled    bool   `json:"disabled"`
	CreatedAt   int64  `json:"createdAt"`
}

type AdminUserSummary struct {
	User
	JwxtStatus       string `json:"jwxtStatus"`
	ArmedJobs        int    `json:"armedJobs"`
	TotalJobs        int    `json:"totalJobs"`
	SucceededJobs    int    `json:"succeededJobs"`
	LastVerifiedAt   int64  `json:"lastVerifiedAt"`
	IsBootstrapAdmin bool   `json:"isBootstrapAdmin"`
}

type AdminJobSummary struct {
	Job
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
}

type AdminJobFilter struct {
	Status          string
	Mode            string
	Username        string
	IncludeArchived bool
	Limit           int
	Offset          int
}

type AdminOverviewStats struct {
	TotalUsers      int            `json:"totalUsers"`
	ActiveUsers     int            `json:"activeUsers"`
	DisabledUsers   int            `json:"disabledUsers"`
	AdminUsers      int            `json:"adminUsers"`
	ConnectedJwxt   int            `json:"connectedJwxt"`
	CatalogCourses  int            `json:"catalogCourses"`
	TotalInvites    int            `json:"totalInvites"`
	ActiveInvites   int            `json:"activeInvites"`
	TotalJobs       int            `json:"totalJobs"`
	JobsByStatus    map[string]int `json:"jobsByStatus"`
	TotalAuditLogs  int            `json:"totalAuditLogs"`
}

type AdminAuditLog struct {
	ID          int64  `json:"id"`
	ActorID     string `json:"actorId"`
	ActorName   string `json:"actorName"`
	Module      string `json:"module"`
	Action      string `json:"action"`
	TargetID    string `json:"targetId"`
	TargetLabel string `json:"targetLabel"`
	Reason      string `json:"reason"`
	Summary     string `json:"summary"`
	CreatedAt   int64  `json:"createdAt"`
}

type AdminAuditFilter struct {
	Module string
	Actor  string
	Query  string
	Limit  int
	Offset int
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

type JwxtAccount struct {
	UserID                  string `json:"userId"`
	StudentNo               string `json:"studentNo"`
	PasswordCiphertext      string `json:"-"`
	SessionCookieCiphertext string `json:"-"`
	LastVerifiedAt          int64  `json:"lastVerifiedAt"`
	Status                  string `json:"status"`
	LastError               string `json:"lastError"`
	Version                 int64  `json:"version"`
	UpdatedAt               int64  `json:"updatedAt"`
}

type Course struct {
	ClassID      string  `json:"classId"`
	Category     string  `json:"category"`
	Endpoint     string  `json:"endpoint"`
	CourseCode   string  `json:"courseCode"`
	CourseName   string  `json:"courseName"`
	Teacher      string  `json:"teacher"`
	ScheduleRaw  string  `json:"scheduleRaw"`
	Room         string  `json:"room"`
	Campus       string  `json:"campus"`
	Credits      string  `json:"credits"`
	CreditsNum   float64 `json:"creditsNum"`
	Module       string  `json:"module"`
	CourseType   string  `json:"courseType"`
	Capacity     int     `json:"capacity"`
	Seats        int     `json:"seats"`
	ConflictText string  `json:"conflictText"`
	ObservedAt   int64   `json:"observedAt"`
}

type GlobalSettings struct {
	SelectionTerm           string `json:"selectionTerm"`
	RoundNumber             int    `json:"roundNumber"`
	AutoNext                bool   `json:"autoNext"`
	FireMode                string `json:"fireMode"` // "auto" | "manual"
	RoundCheckedAt          int64  `json:"roundCheckedAt"`
	RoundSyncError          string `json:"roundSyncError,omitempty"`
	FireAt                  int64  `json:"fireAt"`
	LeadMs                  int64  `json:"leadMs"`
	WaveIntervalMs          uint64 `json:"waveIntervalMs"`
	MaxWaves                int    `json:"maxWaves"`
	MaxConcurrentGroups     int    `json:"maxConcurrentGroups"`
	CatalogSyncedAt         int64  `json:"catalogSyncedAt"`
	InviteRequired          *bool  `json:"inviteRequired,omitempty"`
	EffectiveInviteRequired bool   `json:"effectiveInviteRequired"`
	MaxArmedJobsPerUser     int    `json:"maxArmedJobsPerUser"`
	CurriculumCooldownMin   int    `json:"curriculumCooldownMin"`
	DispatchPaused          bool   `json:"dispatchPaused"`
	MaintenanceMode         bool   `json:"maintenanceMode"`
	AnnouncementText        string `json:"announcementText"`
	AnnouncementLevel       string `json:"announcementLevel"`
	AnnouncementExpiresAt   int64  `json:"announcementExpiresAt"`
	Version                 int64  `json:"version"`
}

type Job struct {
	ID                  string      `json:"id"`
	UserID              string      `json:"userId"`
	UserRole            string      `json:"-"`
	Name                string      `json:"name"`
	Mode                string      `json:"mode"` // "scheduled" | "watch"
	PersonalRound       int         `json:"personalRound"`
	WatchPolicy         string      `json:"watchPolicy"`
	FallbackOnConflict  bool        `json:"fallbackOnConflict"`
	FireAt              int64       `json:"fireAt"`
	LeadMs              int64       `json:"leadMs"`
	WaveIntervalMs      uint64      `json:"waveIntervalMs"`
	MaxWaves            int         `json:"maxWaves"`
	MaxConcurrentGroups int         `json:"maxConcurrentGroups"`
	WatchIntervalMs     int         `json:"watchIntervalMs"`
	Status              string      `json:"status"`
	RunID               string      `json:"runId,omitempty"`
	DispatchedAt        int64       `json:"dispatchedAt,omitempty"`
	LastEngineSeq       uint64      `json:"lastEngineSeq,omitempty"`
	Archived            bool        `json:"archived"`
	LastError           string      `json:"lastError"`
	Version             int64       `json:"version"`
	CreatedAt           int64       `json:"createdAt"`
	UpdatedAt           int64       `json:"updatedAt"`
	Targets             []JobTarget `json:"targets"`
}

type JobTarget struct {
	ID             string `json:"id"`
	JobID          string `json:"jobId"`
	GroupKey       string `json:"groupKey"`
	Priority       int    `json:"priority"`
	ClassID        string `json:"classId"`
	Endpoint       string `json:"endpoint"`
	CourseName     string `json:"courseName"`
	Teacher        string `json:"teacher"`
	ScheduleRaw    string `json:"scheduleRaw"`
	Status         string `json:"status"`
	ReconcileLevel string `json:"reconcileLevel"`
	LastError      string `json:"lastError"`
	UpdatedAt      int64  `json:"updatedAt"`
}

type Attempt struct {
	ID          int64  `json:"id"`
	JobID       string `json:"jobId"`
	RunID       string `json:"runId"`
	EngineSeq   uint64 `json:"engineSeq"`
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

type JobEvent struct {
	ID        int64  `json:"id"`
	JobID     string `json:"jobId"`
	RunID     string `json:"runId"`
	Source    string `json:"source"`
	Stage     string `json:"stage"`
	Detail    string `json:"detail"`
	AtMS      int64  `json:"atMs"`
	ElapsedUS int64  `json:"elapsedUs"`
}

type AcademicPrefs struct {
	UserID              string  `json:"userId"`
	CurrentSemester     int     `json:"currentSemester"`
	Campus              string  `json:"campus"`
	TargetCredits       float64 `json:"targetCredits"`
	NoEarlyMorning      bool    `json:"noEarlyMorning"`
	AvoidBlack          bool    `json:"avoidBlack"`
	PreferCompact       bool    `json:"preferCompact"`
	IncludeFullForWatch bool    `json:"includeFullForWatch"`
	MinorActive         bool    `json:"minorActive"`
	Strategy            string  `json:"strategy"`
	UpdatedAt           int64   `json:"updatedAt"`
}

type OutboxEntry struct {
	ID          int64           `json:"id"`
	Kind        string          `json:"kind"` // "job_dossier" | "seat_observation" | "catalog_snapshot"
	Payload     json.RawMessage `json:"payload"`
	Attempts    int             `json:"attempts"`
	AvailableAt int64           `json:"availableAt"`
	CreatedAt   int64           `json:"createdAt"`
}

type ReconciliationUpdate struct {
	ClassID        string
	TargetID       string
	GroupKey       string
	Confirmed      bool
	ReconcileLevel string
	Detail         string
}
