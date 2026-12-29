package oms

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"socl-x/internal/engineclient"
	"socl-x/internal/jwxt"
	"socl-x/internal/store"
)

type groupOrder struct {
	key     string
	minPrio int
	items   []store.JobTarget
}

// Run independent class checks concurrently, keeping both the per-class
// sequence and every group's priority order. Never dispatch an unchecked class.
func (m *Manager) checkGroups(ctx context.Context, cookie, batch string, ordered []groupOrder, opens time.Time) ([]engineclient.TargetGroup, error) {
	type result struct {
		target store.JobTarget
		kind   int
		err    error
	}
	results := make([][]result, len(ordered))
	queue := make(chan *result)
	probe, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var stopOnce sync.Once
	var stopErr error

	var budgetTimer *time.Timer
	// Once the first choice is ready, a slow lower-priority page may use any
	// spare preparation time, but cannot hold a ready job indefinitely.
	defer func() {
		if budgetTimer != nil {
			budgetTimer.Stop()
		}
	}()
	for range 3 {
		wg.Go(func() {
			for r := range queue {
				if probe.Err() != nil {
					r.err = probe.Err()
					continue
				}
				start := time.Now()
				single, finish := context.WithTimeout(probe, 3*time.Second)
				select {
				case m.batchSlots <- struct{}{}:
					r.kind, r.err = m.jwxt.CheckCandidate(single, cookie, batch, r.target.ClassID)
					<-m.batchSlots
				case <-single.Done():
					r.err = single.Err()
				}
				finish()
				if r.err == nil && r == &results[0][0] {
					budgetTimer = time.AfterFunc(max(200*time.Millisecond, time.Until(opens)-100*time.Millisecond), cancel)
				}
				if errors.Is(r.err, jwxt.ErrSession) || errors.Is(r.err, jwxt.ErrPortalDenied) {
					stopOnce.Do(func() { stopErr = r.err; cancel() })
				}
				detail := "资格通过"
				if r.err != nil {
					detail = "未通过，已隔离"
				}
				record(ctx, "candidate", fmt.Sprintf("教学班 %s · %s", r.target.ClassID, detail), start)
			}
		})
	}
	// Queue first choices across groups before alternatives.
	maxLen := 0
	for i, g := range ordered {
		results[i] = make([]result, len(g.items))
		maxLen = max(maxLen, len(g.items))
	}
	for k := 0; k < maxLen; k++ {
		for i, g := range ordered {
			if k < len(g.items) {
				r := &results[i][k]
				r.target = g.items[k]
				queue <- r
			}
		}
	}
	close(queue)
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if stopErr != nil {
		return nil, stopErr
	}
	groups := make([]engineclient.TargetGroup, 0, len(ordered))
	var rejected error
	for i, g := range ordered {
		group := engineclient.TargetGroup{GroupKey: g.key}
		blocked := false
		for _, r := range results[i] {
			it := r.target
			if blocked && r.err == nil {
				r.err = errors.New("更高优先级志愿未通过核验，本次未提交该替补")
			}
			if r.err != nil {
				blocked = true
				if errors.Is(r.err, context.Canceled) || errors.Is(r.err, context.DeadlineExceeded) {
					r.err = errors.New("资格检查超时，本次未提交该教学班")
				}
				rejected = r.err
				_ = m.store.UpdateTargetStatus(ctx, it.ID, "failed", r.err.Error())
				continue
			}
			group.Candidates = append(group.Candidates, engineclient.TargetCandidate{Cxxdlx: r.kind, TargetID: it.ID, ClassID: it.ClassID, Endpoint: it.Endpoint, Name: it.CourseName})
		}
		if len(group.Candidates) > 0 {
			groups = append(groups, group)
		}
	}
	if len(groups) == 0 {
		return nil, rejected
	}
	return groups, nil
}
