package oms

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"socl-x/internal/auth"
	"socl-x/internal/engineclient"
	"socl-x/internal/jwxt"
	"socl-x/internal/store"
)

type groupOrder struct {
	key     string
	minPrio int
	items   []store.JobTarget
}

type candidateOutcome struct {
	target store.JobTarget
	kind   int
	err    error
}

// checkGroups validates candidates concurrently without mutating DB targets prematurely.
// The fallback cutoff timer starts ONLY once ALL groups' priority-1 candidates settle,
// protecting every group's first choice even under slow portal responses.
func (m *Manager) checkGroups(ctx context.Context, cookie, batch string, ordered []groupOrder, opens time.Time) ([]engineclient.TargetGroup, []candidateOutcome, error) {
	if len(ordered) == 0 {
		return nil, nil, errors.New("没有可提交的志愿")
	}

	results := make([][]candidateOutcome, len(ordered))
	prio1Total := int32(len(ordered))
	var prio1Done atomic.Int32

	queue := make(chan *candidateOutcome)
	probe, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var stopOnce sync.Once
	var stopErr error
	var timerMu sync.Mutex
	var budgetTimer *time.Timer
	defer func() {
		timerMu.Lock()
		if budgetTimer != nil {
			budgetTimer.Stop()
		}
		timerMu.Unlock()
	}()

	isFirstChoice := make(map[*candidateOutcome]bool, len(ordered))
	for i, g := range ordered {
		results[i] = make([]candidateOutcome, len(g.items))
		for k, it := range g.items {
			results[i][k].target = it
			if k == 0 {
				isFirstChoice[&results[i][k]] = true
			}
		}
	}

	workers := min(3, max(1, len(ordered)))
	for range workers {
		wg.Go(func() {
			for r := range queue {
				if probe.Err() != nil {
					r.err = probe.Err()
					if isFirstChoice[r] && prio1Done.Add(1) == prio1Total {
						timerMu.Lock()
						if budgetTimer == nil && probe.Err() == nil {
							budgetTimer = time.AfterFunc(max(200*time.Millisecond, time.Until(opens)-100*time.Millisecond), cancel)
						}
						timerMu.Unlock()
					}
					continue
				}
				start := time.Now()
				single, finish := context.WithTimeout(probe, 3*time.Second)
				select {
				case m.candidateSlots <- struct{}{}:
					r.kind, r.err = m.portal.CheckCandidate(single, cookie, batch, r.target.ClassID)
					<-m.candidateSlots
				case <-single.Done():
					r.err = single.Err()
				}
				finish()

				// Start cutoff timer ONLY after every group's priority-1 check completes.
				if isFirstChoice[r] && prio1Done.Add(1) == prio1Total {
					timerMu.Lock()
					if budgetTimer == nil && probe.Err() == nil {
						budgetTimer = time.AfterFunc(max(200*time.Millisecond, time.Until(opens)-100*time.Millisecond), cancel)
					}
					timerMu.Unlock()
				}
				if errors.Is(r.err, jwxt.ErrSession) || errors.Is(r.err, auth.ErrPortalSession) || errors.Is(r.err, jwxt.ErrPortalDenied) {
					stopOnce.Do(func() { stopErr = r.err; cancel() })
				}
				detail := "资格通过"
				if r.err != nil {
					detail = "未通过，已隔离"
				}
				_ = m.record(ctx, "candidate", fmt.Sprintf("教学班 %s · %s", r.target.ClassID, detail), start)
			}
		})
	}

	maxLen := 0
	for _, g := range ordered {
		maxLen = max(maxLen, len(g.items))
	}
	for k := 0; k < maxLen; k++ {
		for i := range ordered {
			if k < len(ordered[i].items) {
				queue <- &results[i][k]
			}
		}
	}
	close(queue)
	wg.Wait()

	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	if stopErr != nil {
		return nil, nil, stopErr
	}

	groups := make([]engineclient.TargetGroup, 0, len(ordered))
	var failures []candidateOutcome
	var rejected error
	for i, g := range ordered {
		group := engineclient.TargetGroup{GroupKey: g.key}
		blocked := false
		for _, r := range results[i] {
			if blocked && r.err == nil {
				r.err = errors.New("更高优先级志愿未通过核验，本次未提交该替补")
			}
			if r.err != nil {
				blocked = true
				if errors.Is(r.err, context.Canceled) || errors.Is(r.err, context.DeadlineExceeded) {
					r.err = errors.New("资格检查超时，本次未提交该教学班")
				}
				rejected = r.err
				failures = append(failures, r)
				continue
			}
			group.Candidates = append(group.Candidates, engineclient.TargetCandidate{
				Cxxdlx:   r.kind,
				TargetID: r.target.ID,
				ClassID:  r.target.ClassID,
				Endpoint: r.target.Endpoint,
				Name:     r.target.CourseName,
			})
		}
		if len(group.Candidates) > 0 {
			groups = append(groups, group)
		}
	}
	if len(groups) == 0 {
		return nil, failures, rejected
	}
	return groups, failures, nil
}
