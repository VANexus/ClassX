package oms

import (
	"context"
	"errors"
	"fmt"
	"time"

	"socl-x/internal/engineclient"
	"socl-x/internal/jwxt"
)

// A late-published entry can become usable between the session check and
// opening. Reserve the final 25ms for the opening probe, even if a read hangs.
func probeRound(ctx context.Context, opens time.Time, lookup func(context.Context) (string, error)) (string, error) {
	if !time.Now().Before(opens) {
		return lookup(ctx)
	}
	early, cancel := context.WithDeadline(ctx, opens.Add(-25*time.Millisecond))
	defer cancel()
	id, err := lookup(early)
	if errors.Is(err, context.DeadlineExceeded) && early.Err() != nil && ctx.Err() == nil {
		return "", jwxt.ErrPortalTemporary
	}
	return id, err
}

// The cutoff is anchored to the corrected opening, including across login
// renewal. All retries are read-only. A rate limit or ambiguous list stops us.
func (p *roundPacer) waitForRound(ctx context.Context, opens time.Time, key roundKey, lookup func(context.Context) (string, error)) (string, error) {
	deadline := opens.Add(2 * time.Minute)
	probe, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	group, leave := p.join(key)
	defer leave()
	ready := group.ready
	var failures, n int
	var notified, checkedOpening bool
	for probe.Err() == nil {
		if left := time.Until(opens); left > 0 && left < 40*time.Millisecond {
			if waitFor(probe, left) != nil {
				break
			}
		}
		started := time.Now()
		elapsed := started.Sub(opens)
		inWindow := elapsed >= -quickWindow && elapsed < quickWindow
		// Preserve one ordinary per-account check at opening. All extra
		// checks share the process-wide budget, except a one-off wake-up.
		atOpening := elapsed >= 0 && !checkedOpening
		extra := inWindow && !atOpening && !notified
		if extra && !p.take(started) {
			var err error
			notified, err = waitForNotice(probe, nextRoundProbe(opens, started, time.Now()), ready)
			if err != nil {
				break
			}
			continue
		}
		if notified {
			ready = nil
			notified = false
		}
		if elapsed >= 0 {
			checkedOpening = true
		}
		n++
		id, err := probeRound(probe, opens, lookup)
		var cooldown time.Time
		if errors.Is(err, jwxt.ErrPortalDenied) {
			cooldown = opens.Add(quickWindow)
		} else if errors.Is(err, jwxt.ErrPortalTemporary) && extra {
			cooldown = time.Now().Add(time.Second)
		}
		p.finish(extra, cooldown)
		if probe.Err() != nil {
			break
		}
		if err == nil {
			group.once.Do(func() { close(group.ready) })
			detail := fmt.Sprintf("第 %d 次检查确认可选批次", n)
			if lead := time.Until(opens); lead > 0 {
				detail += fmt.Sprintf(" · 提前 %d ms 锁定", lead.Milliseconds())
			}
			record(ctx, "batch_ready", detail, started)
			return id, nil
		}
		if !errors.Is(err, jwxt.ErrNoRound) && !errors.Is(err, jwxt.ErrPortalTemporary) {
			record(ctx, "batch_stop", "批次检查终止，未提交", started)
			return "", err
		}
		pause := time.Second
		detail := "入口未开放"
		if errors.Is(err, jwxt.ErrPortalTemporary) {
			failures++
			pause = time.Second << min(failures-1, 2)
			detail = "教务暂时不可用"
		} else {
			failures = 0
		}
		record(ctx, "batch_check", fmt.Sprintf("第 %d 次 · %s", n, detail), started)
		if failures == 0 {
			pause = nextRoundProbe(opens, started, time.Now())
			if last := time.Until(deadline) - 150*time.Millisecond; last > 0 && pause > last {
				pause = last
			}
		} else if started.Before(opens) {
			pause = time.Until(opens)
		}
		if failures == 0 && elapsed < quickWindow {
			notified, err = waitForNotice(probe, pause, ready)
			if err != nil {
				break
			}
		} else if waitFor(probe, pause) != nil {
			break
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return "", errors.New("开抢后 120 秒内未能确认可选批次，未提交选课")
}

func waitFor(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func (m *Manager) checkedSession(ctx context.Context, userID string) (string, error) {
	cookie, err := m.sessions.Ensure(ctx, userID)
	if err == nil || errors.Is(err, jwxt.ErrRebind) || errors.Is(err, jwxt.ErrSession) {
		return cookie, err
	}
	if e := waitFor(ctx, time.Second); e != nil {
		return "", e
	}
	return m.sessions.Ensure(ctx, userID)
}

// Check both dependencies during preparation, then check the live session
// again close to the school deadline. Never hand an unchecked clock to Rust.
func (m *Manager) scheduledChecks(ctx context.Context, userID string, at time.Time) (string, engineclient.CalibrationResult, error) {
	type sample struct {
		clock engineclient.CalibrationResult
		err   error
	}
	var clock engineclient.CalibrationResult
	retried, final := false, false
	for {
		started := time.Now()
		ready := make(chan sample, 1)
		go func() {
			c, e := m.engine.FreshClock(ctx, m.jwxt.BaseURL)
			ready <- sample{c, e}
		}()
		cookie, err := m.checkedSession(ctx, userID)
		if err == nil {
			record(ctx, "login", "教务登录有效", started)
		} else {
			record(ctx, "login_failed", "教务登录检查未通过", started)
		}
		if ctx.Err() != nil {
			return "", clock, ctx.Err()
		}
		if errors.Is(err, jwxt.ErrRebind) || errors.Is(err, jwxt.ErrSession) {
			return "", clock, err
		}
		result := <-ready
		if result.err != nil {
			err = result.err
		}
		if err != nil {
			// Allow one last preflight after a temporary outage when there
			// is still time. A failed probe never authorizes a submission.
			if !retried && !final && time.Until(at) > 20*time.Second {
				retried = true
				if e := waitFor(ctx, 4*time.Second); e != nil {
					return "", clock, e
				}
				continue
			}
			return "", clock, err
		}
		clock = result.clock
		record(ctx, "clock", fmt.Sprintf("教务偏移 %.1f ms · RTT %d µs", clock.ServerOffsetMs, clock.RTTP50Us), started)
		m.hub.Publish(userID, "clock_sample", clock)
		delay := time.Until(at) - clock.Offset() - 12*time.Second
		if final || delay <= 0 {
			return cookie, clock, nil
		}
		final = true
		if err = waitFor(ctx, delay); err != nil {
			return "", clock, err
		}
	}
}
