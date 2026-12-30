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

// roundKey identifies a published round window (not per-account corrected time).
type roundKey struct {
	at     int64
	number int
}

type roundNotice struct {
	ready chan struct{}
	users int
	once  sync.Once
}

type roundSlot struct {
	busy bool
	next time.Time
}

// roundPacer scopes busy/cooldown state PER roundKey so denial or slowness in one round
// never starves discovery in another round.
type roundPacer struct {
	mu      sync.Mutex
	waiters map[roundKey]*roundNotice
	slots   map[roundKey]*roundSlot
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
			if s := p.slots[key]; s != nil && !s.busy {
				delete(p.slots, key)
			}
		}
	}
}

func (p *roundPacer) slotLocked(key roundKey) *roundSlot {
	if p.slots == nil {
		p.slots = make(map[roundKey]*roundSlot)
	}
	s := p.slots[key]
	if s == nil {
		s = &roundSlot{}
		p.slots[key] = s
	}
	return s
}

func (p *roundPacer) take(key roundKey, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.slotLocked(key)
	if s.busy || now.Before(s.next) {
		return false
	}
	s.busy = true
	s.next = now.Add(quickPeriod * 3 / 4)
	return true
}

func (p *roundPacer) finish(key roundKey, extra bool, until time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.slotLocked(key)
	if extra {
		s.busy = false
	}
	if until.After(s.next) {
		s.next = until
	}
}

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
	const grace = 60 * time.Millisecond
	wait := time.Second - (elapsed-grace)%time.Second
	if wait < time.Second/2 {
		wait += time.Second
	}
	return wait
}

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
