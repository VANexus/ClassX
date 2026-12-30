package reputation

const (
	StatusActive  = "active"
	StatusHidden  = "hidden"
	StatusDeleted = "deleted"

	TierRed     = "red"
	TierNeutral = "neutral"
	TierBlack   = "black"
	TierUnrated = "unrated"

	MatchExact       = "exact"
	MatchTeacherOnly = "teacher_only"
	MatchCourseOnly  = "course_only"
	MatchNone        = "none"

	AliasCourse  = "course"
	AliasTeacher = "teacher"

	DiffAdded          = "added"
	DiffChanged        = "changed"
	DiffManualConflict = "manual_conflict"
	DiffUnchanged      = "unchanged"
)

// EntryPayload is the plaintext domain payload that is ONLY kept in RAM
// and always stored encrypted as AES-256-GCM ciphertext in MongoDB.
type EntryPayload struct {
	Board        string   `json:"board"`
	CourseName   string   `json:"courseName"`
	TeacherName  string   `json:"teacherName"`
	Score        *float64 `json:"score"`
	StatsSummary string   `json:"statsSummary"`
	Campus       string   `json:"campus"`
	Reasons      string   `json:"reasons"`
	Attendance   string   `json:"attendance"`
	ExamMode     string   `json:"examMode"`
	Grading      string   `json:"grading"`
	Notes        string   `json:"notes,omitempty"`
	SourceTag    string   `json:"sourceTag,omitempty"`
}

// EncryptedEntryDoc contains ZERO plaintext business fields on disk in MongoDB.
type EncryptedEntryDoc struct {
	EntryID           string   `bson:"entry_id" json:"entryId"`
	PairHMAC          string   `bson:"pair_hmac" json:"pairHmac"`
	CourseHMAC        string   `bson:"course_hmac" json:"courseHmac"`
	TeacherHMACs      []string `bson:"teacher_hmacs" json:"teacherHmacs"`
	Status            string   `bson:"status" json:"status"`
	ManualEdited      bool     `bson:"manual_edited" json:"manualEdited"`
	PayloadCiphertext string   `bson:"payload_ct" json:"payloadCt"`
	Version           int64    `bson:"version" json:"version"`
	CreatedAt         int64    `bson:"created_at" json:"createdAt"`
	UpdatedAt         int64    `bson:"updated_at" json:"updatedAt"`
	UpdatedBy         string   `bson:"updated_by" json:"updatedBy"`
}

type AliasPayload struct {
	Kind string `json:"kind"` // "course" | "teacher"
	From string `json:"from"`
	To   string `json:"to"`
	Note string `json:"note,omitempty"`
}

type EncryptedAliasDoc struct {
	AliasID           string `bson:"alias_id" json:"aliasId"`
	Kind              string `bson:"kind" json:"kind"`
	FromHMAC          string `bson:"from_hmac" json:"fromHmac"`
	PayloadCiphertext string `bson:"payload_ct" json:"payloadCt"`
	UpdatedAt         int64  `bson:"updated_at" json:"updatedAt"`
	UpdatedBy         string `bson:"updated_by" json:"updatedBy"`
}

type AuditPayload struct {
	Summary string `json:"summary"`
	Before  any    `json:"before,omitempty"`
	After   any    `json:"after,omitempty"`
}

type EncryptedAuditDoc struct {
	LogID             string `bson:"log_id" json:"logId"`
	EntryID           string `bson:"entry_id" json:"entryId"`
	Action            string `bson:"action" json:"action"`
	ActorID           string `bson:"actor_id" json:"actorId"`
	ActorName         string `bson:"actor_name" json:"actorName"`
	SummaryCiphertext string `bson:"summary_ct" json:"summaryCt"`
	AtMS              int64  `bson:"at_ms" json:"atMs"`
}

// MatchBadge is the compact summary attached to course catalog listings.
type MatchBadge struct {
	EntryID             string   `json:"entryId"`
	MatchLevel          string   `json:"matchLevel"`
	Tier                string   `json:"tier"`
	Score               *float64 `json:"score,omitempty"`
	LowSample           bool     `json:"lowSample,omitempty"`
	SampleCount         int      `json:"sampleCount,omitempty"`
	AttendanceTag       string   `json:"attendanceTag,omitempty"`
	ExamTag             string   `json:"examTag,omitempty"`
	GradingTag          string   `json:"gradingTag,omitempty"`
	TeacherBlackWarning bool     `json:"teacherBlackWarning,omitempty"`
	MatchNote           string   `json:"matchNote,omitempty"`
}

// EntryDetail is decrypted on demand for a single entry ID.
type EntryDetail struct {
	EntryID             string   `json:"entryId"`
	Tier                string   `json:"tier"`
	LowSample           bool     `json:"lowSample"`
	SampleCount         int      `json:"sampleCount"`
	AttendanceTag       string   `json:"attendanceTag,omitempty"`
	ExamTag             string   `json:"examTag,omitempty"`
	GradingTag          string   `json:"gradingTag,omitempty"`
	TeacherBlackWarning bool     `json:"teacherBlackWarning,omitempty"`
	OtherTeacherCount   int      `json:"otherTeacherCount,omitempty"`
	UpdatedAt           int64    `json:"updatedAt"`
	Payload             EntryPayload `json:"payload"`
}

type AdminEntryView struct {
	EntryID      string       `json:"entryId"`
	Status       string       `json:"status"`
	ManualEdited bool         `json:"manualEdited"`
	Tier         string       `json:"tier"`
	LowSample    bool         `json:"lowSample"`
	SampleCount  int          `json:"sampleCount"`
	Version      int64        `json:"version"`
	CreatedAt    int64        `json:"createdAt"`
	UpdatedAt    int64        `json:"updatedAt"`
	UpdatedBy    string       `json:"updatedBy"`
	Payload      EntryPayload `json:"payload"`
}

type AdminQuery struct {
	Query        string
	Tier         string
	Status       string
	Campus       string
	Board        string
	ManualOnly   bool
	Page         int
	PageSize     int
}

type AdminListResult struct {
	Items    []AdminEntryView `json:"items"`
	Total    int              `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"pageSize"`
	Boards   []string         `json:"boards"`
	Campuses []string         `json:"campuses"`
	Stats    ReputationStats  `json:"stats"`
}

type ReputationStats struct {
	Total       int `json:"total"`
	Active      int `json:"active"`
	Hidden      int `json:"hidden"`
	Red         int `json:"red"`
	Neutral     int `json:"neutral"`
	Black       int `json:"black"`
	Unrated     int `json:"unrated"`
	ManualCount int `json:"manualCount"`
}

type AliasView struct {
	AliasID   string `json:"aliasId"`
	Kind      string `json:"kind"`
	From      string `json:"from"`
	To        string `json:"to"`
	Note      string `json:"note,omitempty"`
	UpdatedAt int64  `json:"updatedAt"`
	UpdatedBy string `json:"updatedBy"`
}

type AuditView struct {
	LogID     string `json:"logId"`
	EntryID   string `json:"entryId"`
	Action    string `json:"action"`
	ActorID   string `json:"actorId"`
	ActorName string `json:"actorName"`
	Summary   string `json:"summary"`
	AtMS      int64  `json:"atMs"`
}

type ImportDiffItem struct {
	Kind          string       `json:"kind"`
	EntryID       string       `json:"entryId,omitempty"`
	CourseName    string       `json:"courseName"`
	TeacherName   string       `json:"teacherName"`
	OldScore      *float64     `json:"oldScore,omitempty"`
	NewScore      *float64     `json:"newScore,omitempty"`
	ChangedFields []string     `json:"changedFields,omitempty"`
}

type ImportPreview struct {
	PreviewToken    string           `json:"previewToken"`
	TotalRows       int              `json:"totalRows"`
	AddedCount      int              `json:"addedCount"`
	ChangedCount    int              `json:"changedCount"`
	ConflictCount   int              `json:"conflictCount"`
	UnchangedCount  int              `json:"unchangedCount"`
	InvalidRows     []string         `json:"invalidRows,omitempty"`
	Items           []ImportDiffItem `json:"items"`
	ExpiresAt       int64            `json:"expiresAt"`
}

type ImportApplyResult struct {
	Added     int `json:"added"`
	Updated   int `json:"updated"`
	Skipped   int `json:"skipped"`
	Unchanged int `json:"unchanged"`
}

type BackupBundle struct {
	Version    int           `json:"version"`
	ExportedAt int64         `json:"exportedAt"`
	ExportedBy string        `json:"exportedBy"`
	Entries    []BackupEntry `json:"entries"`
	Aliases    []AliasPayload `json:"aliases"`
}

type BackupEntry struct {
	EntryID      string       `json:"entryId"`
	Status       string       `json:"status"`
	ManualEdited bool         `json:"manualEdited"`
	Payload      EntryPayload `json:"payload"`
	UpdatedAt    int64        `json:"updatedAt"`
	UpdatedBy    string       `json:"updatedBy"`
}

type Actor struct {
	ID   string
	Name string
}

type GapItem struct {
	CourseName      string   `json:"courseName"`
	Teacher         string   `json:"teacher"`
	Campus          string   `json:"campus,omitempty"`
	Category        string   `json:"category,omitempty"`
	ClassCount      int      `json:"classCount"`
	GapType         string   `json:"gapType"` // "unmatched" | "low_sample"
	MatchLevel      string   `json:"matchLevel,omitempty"`
	ExistingEntryID string   `json:"existingEntryId,omitempty"`
	Score           *float64 `json:"score,omitempty"`
	SampleCount     int      `json:"sampleCount,omitempty"`
}

type GapReport struct {
	TotalCourses   int       `json:"totalCourses"`
	MatchedExact   int       `json:"matchedExact"`
	MatchedTeacher int       `json:"matchedTeacher"`
	MatchedCourse  int       `json:"matchedCourse"`
	UnmatchedCount int       `json:"unmatchedCount"`
	LowSampleCount int       `json:"lowSampleCount"`
	CoveragePct    float64   `json:"coveragePct"`
	Gaps           []GapItem `json:"gaps"`
}
