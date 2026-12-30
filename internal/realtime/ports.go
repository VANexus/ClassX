package realtime

import (
	"context"
	"time"
)

// StreamEvent represents one resumable telemetry record delivered over SSE.
type StreamEvent struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	At      int64  `json:"atUnixMs"`
	Payload any    `json:"payload"`
}

// ClockSample is stored in Redis so all control instances share recent calibration results.
type ClockSample struct {
	ServerOffsetMs float64 `json:"server_offset_ms"`
	RTTP50Us       uint64  `json:"rtt_p50_us"`
	RTTP99Us       uint64  `json:"rtt_p99_us"`
	JitterUs       uint64  `json:"jitter_us"`
	Samples        int     `json:"samples"`
}

// Bus provides volatile coordination only (never authoritative submission state).
type Bus interface {
	PublishUserEvent(ctx context.Context, userID, eventType string, payload any) (string, error)
	// SubscribeUserStream replays events strictly after lastID ("" or "0-0" skips replay)
	// and closes immediately if PublishKick(userID) is triggered.
	SubscribeUserStream(ctx context.Context, userID, lastID string) (<-chan StreamEvent, func(), error)
	PublishKick(ctx context.Context, userID string) error

	StoreCaptchaSession(ctx context.Context, nonce, jsessionid string, ttl time.Duration) error
	ConsumeCaptchaSession(ctx context.Context, nonce string) (string, error)

  AllowRateLimit(ctx context.Context, key string, limit int64, window time.Duration) (bool, error)
  TryAcquireCooldown(ctx context.Context, key string, ttl time.Duration) (allowed bool, retryAfter time.Duration, err error)
  ReleaseCooldown(ctx context.Context, key string) error

	GetClockCache(ctx context.Context, target string) (ClockSample, bool, error)
	SetClockCache(ctx context.Context, target string, sample ClockSample, ttl time.Duration) error
	InvalidateClockCache(ctx context.Context, target string) error

	Ping(ctx context.Context) error
	Close() error
}
