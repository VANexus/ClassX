package archive

import (
	"context"
	"encoding/json"
)

type JobDossier struct {
	JobID      string          `bson:"job_id" json:"jobId"`
	UserID     string          `bson:"user_id" json:"userId"`
	RunID      string          `bson:"run_id" json:"runId"`
	Name       string          `bson:"name" json:"name"`
	Mode       string          `bson:"mode" json:"mode"`
	Status     string          `bson:"status" json:"status"`
	LastError  string          `bson:"last_error" json:"lastError"`
	Targets    json.RawMessage `bson:"targets" json:"targets"`
	Attempts   json.RawMessage `bson:"attempts" json:"attempts"`
	Events     json.RawMessage `bson:"events" json:"events"`
	ArchivedAt int64           `bson:"archived_at" json:"archivedAt"`
}

type SeatObservation struct {
	OutboxID   int64  `bson:"outbox_id,omitempty" json:"outboxId,omitempty"`
	UserID     string `bson:"user_id" json:"userId"`
	ClassID    string `bson:"class_id" json:"classId"`
	CourseName string `bson:"course_name" json:"courseName"`
	PrevSeats  int    `bson:"prev_seats" json:"prevSeats"`
	Seats      int    `bson:"seats" json:"seats"`
	Delta      int    `bson:"delta" json:"delta"`
	ObservedAt int64  `bson:"observed_at" json:"observedAt"`
}

type CatalogSnapshot struct {
	OutboxID      int64           `bson:"outbox_id,omitempty" json:"outboxId,omitempty"`
	SelectionTerm string          `bson:"selection_term" json:"selectionTerm"`
	Count         int             `bson:"count" json:"count"`
	Courses       json.RawMessage `bson:"courses" json:"courses"`
	SyncedAt      int64           `bson:"synced_at" json:"syncedAt"`
}

// Archive is the strictly asynchronous document store fed from PostgreSQL's outbox.
// Outages here MUST never block scheduling or submission commits.
type Archive interface {
	UpsertJobDossier(ctx context.Context, doc JobDossier) error
	InsertSeatObservation(ctx context.Context, doc SeatObservation) error
	InsertCatalogSnapshot(ctx context.Context, doc CatalogSnapshot) error
	GetJobDossier(ctx context.Context, userID, jobID string) (*JobDossier, error)
	ListSeatObservations(ctx context.Context, classID string, limit int) ([]SeatObservation, error)
	Ping(ctx context.Context) error
	Close(ctx context.Context) error
}
