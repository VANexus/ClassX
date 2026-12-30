package oms

import (
	"context"
	"errors"
	"fmt"
	"time"

	"socl-x/internal/auth"
	"socl-x/internal/clock"
	"socl-x/internal/engineclient"
	"socl-x/internal/jwxt"
)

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

func (p *roundPacer) waitForRound(ctx context.Context, opens time.Time, key roundKey, lookup func(context.Context) (string, error), onRecord func(stage, detail string, started time.Time)) (string, error) {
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
		atOpening := elapsed >= 0 && !checkedOpening
		extra := inWindow && !atOpening && !notified
		if extra && !p.take(key, started) {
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
		p.finish(key, extra, cooldown)
		if probe.Err() != nil {
			break
		}
		if err == nil {
			group.once.Do(func() { close(group.ready) })
			detail := fmt.Sprintf("第 %d 次检查确认可选批次", n)
			if lead := time.Until(opens); lead > 0 {
				detail += fmt.Sprintf(" · 提前 %d ms 锁定", lead.Milliseconds())
			}
			if onRecord != nil {
				onRecord("batch_ready", detail, started)
			}
			return id, nil
		}
		if !errors.Is(err, jwxt.ErrNoRound) && !errors.Is(err, jwxt.ErrPortalTemporary) {
			if onRecord != nil {
				onRecord("batch_stop", "批次检查终止，未提交", started)
			}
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
		if onRecord != nil {
			onRecord("batch_check", fmt.Sprintf("第 %d 次 · %s", n, detail), started)
		}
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
	if err == nil || errors.Is(err, auth.ErrRebindRequired) || errors.Is(err, auth.ErrPortalSession) || errors.Is(err, jwxt.ErrSession) {
		return cookie, err
	}
	if e := waitFor(ctx, time.Second); e != nil {
		return "", e
	}
	return m.sessions.Ensure(ctx, userID)
}

// scheduledChecks runs Phase 1 (T-40s) and forces a fresh Phase 2 calibration (T-12s)
// using the explicit CampusFrame so cached samples never swallow the second check.
func (m *Manager) scheduledChecks(ctx context.Context, userID string, campusAt time.Time) (string, engineclient.CalibrationResult, error) {
	type sample struct {
		clock engineclient.CalibrationResult
		err   error
	}
	var cal engineclient.CalibrationResult
	retried, final := false, false
	baseURL := m.portal.BaseURLString()

	for {
		started := m.clk.Now()
		ready := make(chan sample, 1)
		forceFresh := final
		go func() {
			c, e := m.engine.FreshClock(ctx, baseURL, forceFresh)
			ready <- sample{c, e}
		}()
		cookie, err := m.checkedSession(ctx, userID)
		if err == nil {
			_ = m.record(ctx, "login", "教务登录有效", started)
		} else {
			_ = m.record(ctx, "login_failed", "教务登录检查未通过", started)
		}
		if ctx.Err() != nil {
			return "", cal, ctx.Err()
		}
		if errors.Is(err, auth.ErrRebindRequired) || errors.Is(err, auth.ErrPortalSession) || errors.Is(err, jwxt.ErrSession) {
			return "", cal, err
		}
		result := <-ready
		if result.err != nil {
			err = result.err
		}
		if err != nil {
			frame := clock.CampusFrame{OffsetMs: cal.ServerOffsetMs}
			remaining := frame.RemainingCampus(m.clk, campusAt)
			if !retried && !final && remaining > 20*time.Second {
				retried = true
				if e := waitFor(ctx, 4*time.Second); e != nil {
					return "", cal, e
				}
				continue
			}
			return "", cal, err
		}
		cal = result.clock
		_ = m.record(ctx, "clock", fmt.Sprintf("教务偏移 %.1f ms · RTT %d µs", cal.ServerOffsetMs, cal.RTTP50Us), started)
		m.publish(ctx, userID, "clock_sample", cal)

		frame := clock.CampusFrame{OffsetMs: cal.ServerOffsetMs}
		delay := frame.RemainingCampus(m.clk, campusAt) - 12*time.Second
		if final || delay <= 0 {
			return cookie, cal, nil
		}
		final = true
		if err = waitFor(ctx, delay); err != nil {
			return "", cal, err
		}
	}
}
