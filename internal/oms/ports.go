package oms

import (
	"context"
	"time"

	"socl-x/internal/engineclient"
	"socl-x/internal/jwxt"
	"socl-x/internal/realtime"
	"socl-x/internal/store"
)

// EnginePort abstracts the /v3 Rust execution engine for deterministic testing.
type EnginePort interface {
	CachedClock(ctx context.Context, target string) (engineclient.CalibrationResult, bool)
	FreshClock(ctx context.Context, target string, forceRefresh bool) (engineclient.CalibrationResult, error)
	Warm(ctx context.Context, jobID, baseURL string, count int) error
	ExecuteJob(ctx context.Context, job engineclient.ExecuteJobRequest) error
	GetJobStatus(ctx context.Context, jobID string) (*engineclient.JobStatusResponse, error)
	CancelJob(ctx context.Context, jobID, runID string) error
	AckJob(ctx context.Context, jobID string) error
	StreamEvents(ctx context.Context, jobID string, afterSeq uint64, onEvent func(engineclient.ExecutionEvent) error) error
}

// PortalPort abstracts read-only JWXT selection & catalog operations.
type PortalPort interface {
	BaseURLString() string
	SyncCourses(ctx context.Context, key, cookie string) ([]jwxt.CourseRow, error)
	PrepareScheduledSubmission(ctx context.Context, cookie string, at time.Time, required jwxt.RoundRequirement) (string, error)
	CheckCandidate(ctx context.Context, cookie, batchID, classID string) (int, error)
	ReadResults(ctx context.Context, cookie, batchID string) ([]jwxt.EnrolledCourse, error)
	Timetable(ctx context.Context, cookie string) ([]jwxt.EnrolledCourse, error)
}

// SessionPort abstracts SessionCoordinator.Ensure.
type SessionPort interface {
	Ensure(ctx context.Context, userID string) (string, error)
}

// StorePort is the exact subset of persistence OMS requires.
type StorePort interface {
	store.JobStore
	store.ScheduleStore
	store.OutboxStore
	GetJwxtAccount(ctx context.Context, userID string) (*store.JwxtAccount, error)
}

// BusPort abstracts Redis Streams publishing.
type BusPort = realtime.Bus

// JWXTAdapter wraps *jwxt.Client to satisfy PortalPort without coupling jwxt to oms.
type JWXTAdapter struct {
	Client *jwxt.Client
}

func (a JWXTAdapter) BaseURLString() string { return a.Client.BaseURL }
func (a JWXTAdapter) SyncCourses(ctx context.Context, key, cookie string) ([]jwxt.CourseRow, error) {
	return a.Client.SyncCourses(ctx, key, cookie)
}
func (a JWXTAdapter) PrepareScheduledSubmission(ctx context.Context, cookie string, at time.Time, required jwxt.RoundRequirement) (string, error) {
	return a.Client.PrepareScheduledSubmission(ctx, cookie, at, required)
}
func (a JWXTAdapter) CheckCandidate(ctx context.Context, cookie, batchID, classID string) (int, error) {
	return a.Client.CheckCandidate(ctx, cookie, batchID, classID)
}
func (a JWXTAdapter) ReadResults(ctx context.Context, cookie, batchID string) ([]jwxt.EnrolledCourse, error) {
	return a.Client.ReadResults(ctx, cookie, batchID)
}
func (a JWXTAdapter) Timetable(ctx context.Context, cookie string) ([]jwxt.EnrolledCourse, error) {
	return a.Client.Timetable(ctx, cookie)
}
