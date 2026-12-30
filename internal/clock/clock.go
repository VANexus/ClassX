package clock

import (
	"sync"
	"time"
)

// CampusTZ is China Standard Time (UTC+8), matching university portal timestamps.
var CampusTZ = time.FixedZone("CST", 8*3600)

// Clock isolates wall-clock reads for deterministic scheduling and ITF conformance testing.
type Clock interface {
	Now() time.Time
	NowUnixMs() int64
}

// RealClock delegates directly to the OS clock.
type RealClock struct{}

func (RealClock) Now() time.Time   { return time.Now() }
func (RealClock) NowUnixMs() int64 { return time.Now().UnixMilli() }

// FakeClock allows deterministic time advancement in tests.
type FakeClock struct {
	mu  sync.RWMutex
	now time.Time
}

func NewFakeClock(t time.Time) *FakeClock {
	return &FakeClock{now: t}
}

func (f *FakeClock) Now() time.Time {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.now
}

func (f *FakeClock) NowUnixMs() int64 {
	return f.Now().UnixMilli()
}

func (f *FakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	f.now = f.now.Add(d)
	f.mu.Unlock()
}

func (f *FakeClock) Set(t time.Time) {
	f.mu.Lock()
	f.now = t
	f.mu.Unlock()
}

// CampusFrame converts explicitly between uncorrected host instants and campus wall time.
// offsetMs represents (campusTime - hostTime) in milliseconds.
type CampusFrame struct {
	OffsetMs float64
}

func (c CampusFrame) Offset() time.Duration {
	return time.Duration(c.OffsetMs * float64(time.Millisecond))
}

func (c CampusFrame) CampusNow(clk Clock) time.Time {
	return clk.Now().Add(c.Offset())
}

// HostTimeFor maps a campus-frame instant back to the local host clock frame.
func (c CampusFrame) HostTimeFor(campusInstant time.Time) time.Time {
	return campusInstant.Add(-c.Offset())
}

// RemainingCampus returns (campusTarget - campusNow).
func (c CampusFrame) RemainingCampus(clk Clock, campusTarget time.Time) time.Duration {
	return campusTarget.Sub(c.CampusNow(clk))
}
