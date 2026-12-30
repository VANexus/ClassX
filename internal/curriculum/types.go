package curriculum

import "socl-x/internal/jwxt"

const (
	SourceThreeWay          = "xyjdcx"
	SourceFallbackTimetable = "fallback_timetable"

	StatusCompleted      = "completed"
	StatusEnrolledNow    = "enrolled_now"
	StatusOverdue        = "overdue"
	StatusCurrentTermDue = "current_term_due"
	StatusUpcoming       = "upcoming"

	TagOverdue        = "overdue"
	TagCurrentTerm    = "current_term"
	TagSubModuleReq   = "sub_module_required"
	TagModuleGap      = "module_gap"
	TagCompleted      = "completed"
	TagAlreadyEnrolled = "already_enrolled"
	TagNone           = "none"
)

type TemplateDoc struct {
	TemplateID    string                     `bson:"template_id" json:"templateId"`
	PlanTitle     string                     `bson:"plan_title" json:"planTitle"`
	ContentSHA256 string                     `bson:"content_sha256" json:"contentSha256"`
	ParsedPlan    *jwxt.ParsedCurriculumPlan `bson:"parsed_plan" json:"parsedPlan"`
	RawHTMLGzip   []byte                     `bson:"raw_html_gzip,omitempty" json:"-"`
	UpdatedAt     int64                      `bson:"updated_at" json:"updatedAt"`
}

type UserBindingDoc struct {
	UserID        string `bson:"user_id" json:"userId"`
	TemplateID    string `bson:"template_id" json:"templateId"`
	PlanTitle     string `bson:"plan_title" json:"planTitle"`
	ContentSHA256 string `bson:"content_sha256" json:"contentSha256"`
	FetchedAt     int64  `bson:"fetched_at" json:"fetchedAt"`
	ExpiresAt     int64  `bson:"expires_at" json:"expiresAt"`
}

type ProgressSnapshotDoc struct {
	SnapshotID     string                       `bson:"snapshot_id" json:"snapshotId"`
	UserID         string                       `bson:"user_id" json:"userId"`
	SelectionTerm  string                       `bson:"selection_term" json:"selectionTerm"`
	ContentSHA256  string                       `bson:"content_sha256" json:"contentSha256"`
	Source         string                       `bson:"source" json:"source"`
	ParsedProgress *jwxt.ParsedAcademicProgress `bson:"parsed_progress" json:"parsedProgress"`
	EarnedTotal    float64                      `bson:"earned_total" json:"earnedTotal"`
	FetchedAt      int64                        `bson:"fetched_at" json:"fetchedAt"`
	LastCheckedAt  int64                        `bson:"last_checked_at" json:"lastCheckedAt"`
}

type SnapshotSummary struct {
	SnapshotID    string  `json:"snapshotId"`
	SelectionTerm string  `json:"selectionTerm"`
	Source        string  `json:"source"`
	EarnedTotal   float64 `json:"earnedTotal"`
	DeltaFromPrev float64 `json:"deltaFromPrev,omitempty"`
	FetchedAt     int64   `json:"fetchedAt"`
	LastCheckedAt int64   `json:"lastCheckedAt"`
}

type ModuleGap struct {
	Key        string  `json:"key"`
	Label      string  `json:"label"`
	Required   float64 `json:"required"`
	Earned     float64 `json:"earned"`
	InProgress float64 `json:"inProgress"`
	Gap        float64 `json:"gap"`
}

type SubModuleGap struct {
	ParentCategory string  `json:"parentCategory"`
	Module         string  `json:"module"`
	MinCredits     float64 `json:"minCredits"`
	Earned         float64 `json:"earned"`
	InProgress     float64 `json:"inProgress"`
	Gap            float64 `json:"gap"`
	Satisfied      bool    `json:"satisfied"`
}

type DiagnosedCourse struct {
	Category           string  `json:"category"`
	Nature             string  `json:"nature"`
	Module             string  `json:"module"`
	CourseCode         string  `json:"courseCode"`
	CourseName         string  `json:"courseName"`
	Credits            float64 `json:"credits"`
	SuggestedSemesters []int   `json:"suggestedSemesters"`
	Status             string  `json:"status"`
	EarnedCredits      float64 `json:"earnedCredits"`
	MinorApplicable    bool    `json:"minorApplicable"`
	ExamMode           string  `json:"examMode"`
}

type CoursePlanTag struct {
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Priority int    `json:"priority"`
	Module   string `json:"module,omitempty"`
}

type CacheMeta struct {
	TemplateFetchedAt int64  `json:"templateFetchedAt"`
	TemplateExpiresAt int64  `json:"templateExpiresAt"`
	ProgressFetchedAt int64  `json:"progressFetchedAt"`
	ProgressCheckedAt int64  `json:"progressCheckedAt"`
	ProgressSource    string `json:"progressSource"`
	DegradedReason    string `json:"degradedReason,omitempty"`
}

type Diagnostic struct {
	HasPlan          bool              `json:"hasPlan"`
	PlanTitle        string            `json:"planTitle"`
	College          string            `json:"college"`
	SelectionTerm    string            `json:"selectionTerm"`
	InferredSemester int               `json:"inferredSemester"`
	ActiveSemester   int               `json:"activeSemester"`
	InferredCampus   string            `json:"inferredCampus"`
	ActiveCampus     string            `json:"activeCampus"`
	TotalRequired    float64           `json:"totalRequired"`
	TotalEarned      float64           `json:"totalEarned"`
	TotalInProgress  float64           `json:"totalInProgress"`
	TotalGap         float64           `json:"totalGap"`
	ModuleGaps       []ModuleGap       `json:"moduleGaps"`
	SubModuleGaps    []SubModuleGap    `json:"subModuleGaps"`
	Courses          []DiagnosedCourse `json:"courses"`
	Snapshots        []SnapshotSummary `json:"snapshots"`
	Cache            CacheMeta         `json:"cache"`
}
