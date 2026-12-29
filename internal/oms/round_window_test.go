package oms

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"socl-x/internal/jwxt"
)

func TestConcurrentOpeningDiscovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var p roundPacer
		const users = 40
		opens := time.Now().Add(2 * time.Second)
		visible := opens.Add(321 * time.Millisecond)
		key := roundKey{at: opens.UnixMilli(), number: 4}
		var misses, own, checks atomic.Int32
		var wg sync.WaitGroup
		for i := range users {
			wg.Go(func() {
				mine := fmt.Sprintf("batch-%d", i)
				got, err := p.waitForRound(t.Context(), opens, key, func(ctx context.Context) (string, error) {
					now := time.Now()
					if now.Equal(opens) {
						own.Add(1)
					}
					time.Sleep(8 * time.Millisecond)
					if now.Before(visible) {
						if !now.Equal(opens) {
							misses.Add(1)
						}
						return "", jwxt.ErrNoRound
					}
					checks.Add(1)
					return mine, nil
				})
				if err != nil || got != mine {
					t.Errorf("wrong user result %d %v", i, err)
				}
			})
		}
		wg.Wait()
		t.Logf("%d accounts, %d shared negative probes, %d individual opening probes, %d own confirmations, last confirmed after %v", users, misses.Load(), own.Load(), checks.Load(), time.Since(visible))
		if misses.Load() != 29 || own.Load() != users || checks.Load() != users || time.Since(visible) > 100*time.Millisecond || len(p.waiters) != 0 {
			t.Fatal("shared discovery or cleanup failed")
		}
	})
}

func TestPacerIsolationAndDenial(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var p roundPacer
		opens := time.Now().Add(time.Second)
		key := roundKey{at: opens.UnixMilli(), number: 4}
		other, leave := p.join(roundKey{at: key.at, number: 3})
		defer leave()
		n := 0
		_, err := p.waitForRound(t.Context(), opens, key, func(context.Context) (string, error) { n++; return "", jwxt.ErrPortalDenied })
		if !errors.Is(err, jwxt.ErrPortalDenied) || n != 1 || p.take(time.Now().Add(100*time.Millisecond)) {
			t.Fatal("continued polling after denial")
		}
		_, err = p.waitForRound(t.Context(), opens, key, func(context.Context) (string, error) {
			if !time.Now().Equal(opens) {
				t.Fatal("ignored cooldown or missed scheduled check")
			}
			return "own", nil
		})
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-other.ready:
			t.Fatal("notification crossed rounds")
		default:
		}
	})
}
