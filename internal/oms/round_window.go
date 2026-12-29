package oms

import (
	"context"
	"sync"
	"time"
)

const (
	quickWindow = 2 * time.Second
	quickPeriod = 80 * time.Millisecond
)

// Share only a one-shot notification, never an ID, cookie or decision about
// eligibility. Use the published time, not each job's corrected local clock.
type roundKey struct {
	at     int64
	number int
}
type roundNotice struct {
	ready chan struct{}
	users int
	once  sync.Once
}

type roundPacer struct {
	mu      sync.Mutex
	waiters map[roundKey]*roundNotice
	next    time.Time
	busy    bool
}

func (p *roundPacer) join(key roundKey) (*roundNotice, func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.waiters == nil {
		p.waiters = make(map[roundKey]*roundNotice)
	}
	group := p.waiters[key]
	if group == nil {
		group = &roundNotice{ready: make(chan struct{})}
		p.waiters[key] = group
	}
	group.users++
	return group, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		group.users--
		if group.users == 0 {
			delete(p.waiters, key)
		}
	}
}

// At most one additional read per slot across all jobs. Allow scheduler
// jitter without letting a late wakeup cause a burst of catch-up reads.
func (p *roundPacer) take(now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.busy || now.Before(p.next) {
		return false
	}
	p.busy = true
	p.next = now.Add(quickPeriod * 3 / 4)
	return true
}

func (p *roundPacer) finish(extra bool, until time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if extra {
		p.busy = false
	}
	if until.After(p.next) {
		p.next = until
	}
}

// Missed slots are skipped. Never skip T itself, including after a slow read.
func nextRoundProbe(opens, started, now time.Time) time.Duration {
	elapsed := now.Sub(opens)
	if started.Before(opens) && elapsed >= 0 {
		return 0
	}
	if elapsed < -quickWindow {
		if until := -3*time.Second - elapsed; until >= 250*time.Millisecond {
			return until
		}
		return -quickWindow - elapsed
	}
	if elapsed < quickWindow {
		next := ((elapsed+quickWindow)/quickPeriod+1)*quickPeriod - quickWindow
		// If T landed just before the school enabled the link, make the
		// first follow-up at T+40ms, then T+120ms, T+200ms, etc.
		if elapsed >= 0 {
			half := quickPeriod / 2
			next = ((elapsed+half)/quickPeriod)*quickPeriod + half
			if next == half && started.Sub(opens) < half/2 {
				return next - elapsed
			}
		}
		if next != 0 && next < quickWindow && next-started.Sub(opens) < quickPeriod/2 {
			next += quickPeriod
		}
		return next - elapsed
	}
	// Retain the previous one-second cadence after the short window.
	const grace = 60 * time.Millisecond
	wait := time.Second - (elapsed-grace)%time.Second
	if wait < time.Second/2 {
		wait += time.Second
	}
	return wait
}

// A sibling finding the entrance can wake a waiting task once. This never
// interrupts a failure backoff, and each task must check its own portal.
func waitForNotice(ctx context.Context, d time.Duration, ready <-chan struct{}) (bool, error) {
	if d <= 0 {
		return false, ctx.Err()
	}
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-ready:
		return true, nil
	case <-time.After(d):
		return false, nil
	}
}
