package oms

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"socl-x/internal/auth"
	"socl-x/internal/engineclient"
	"socl-x/internal/jwxt"
	"socl-x/internal/store"
	"socl-x/internal/telemetry"
)

func waitForRound(ctx context.Context, opens time.Time, lookup func(context.Context) (string, error)) (string, error) {
	var p roundPacer
	return p.waitForRound(ctx, opens, roundKey{at: opens.UnixMilli(), number: 4}, lookup)
}

func TestLateRound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		opens := time.Now().Add(160 * time.Millisecond)
		want := []time.Duration{-160 * time.Millisecond, -80 * time.Millisecond, 0, 40 * time.Millisecond, 120 * time.Millisecond, 1120 * time.Millisecond, 1240 * time.Millisecond}
		n := 0
		id, err := waitForRound(t.Context(), opens, func(context.Context) (string, error) {
			if n >= len(want) || time.Since(opens) != want[n] {
				t.Fatalf("unexpected probe %d at %v", n, time.Since(opens))
			}
			n++
			switch n {
			case 5:
				return "", fmt.Errorf("wrapped: %w", jwxt.ErrPortalTemporary)
			case len(want):
				return "new", nil
			default:
				return "", jwxt.ErrNoRound
			}
		})
		if err != nil || id != "new" || n != len(want) {
			t.Fatalf("delayed round missed after %d checks: %v", n, err)
		}
	})
}

func TestRoundPublishedAfterFirstMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		opens := time.Now().Add(12 * time.Second)
		id, err := waitForRound(t.Context(), opens, func(context.Context) (string, error) {
			if time.Since(opens) < 64*time.Second {
				return "", jwxt.ErrNoRound
			}
			return "late", nil
		})
		if err != nil || id != "late" || time.Since(opens) > 65*time.Second {
			t.Fatalf("missed late publication, time=%v error=%v", time.Since(opens), err)
		}
	})
}

func TestRoundDeadlineAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		opens := time.Now()
		n := 0
		id, err := waitForRound(t.Context(), opens, func(context.Context) (string, error) {
			n++
			return "", jwxt.ErrNoRound
		})
		if id != "" || err == nil || time.Since(opens) != 2*time.Minute || n != 145 {
			t.Fatalf("retry limit: checks=%d time=%v error=%v", n, time.Since(opens), err)
		}
		// Starting again (e.g. after a login) must not restart the window.
		_, err = waitForRound(t.Context(), opens, func(context.Context) (string, error) {
			t.Fatal("queried after deadline")
			return "", nil
		})
		if err == nil {
			t.Fatal("expired wait succeeded")
		}
	})
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		time.AfterFunc(100*time.Millisecond, cancel)
		n := 0
		_, err := waitForRound(ctx, time.Now(), func(context.Context) (string, error) {
			n++
			return "", jwxt.ErrNoRound
		})
		if !errors.Is(err, context.Canceled) || n != 2 {
			t.Fatal("cancellation did not stop retry")
		}
	})
}

func TestRoundStopsImmediately(t *testing.T) {
	for _, result := range []error{nil, jwxt.ErrSession, errors.New("ambiguous round")} {
		n := 0
		_, err := waitForRound(t.Context(), time.Now(), func(context.Context) (string, error) {
			n++
			return "result", result
		})
		if err != result || n != 1 {
			t.Fatalf("expected one check, got %d, error %v", n, err)
		}
	}
}

// Expire an initially valid session between the two checks. The second
// response must prevent handoff even with a successful clock measurement.
func TestScheduledRechecksSessionBeforeDispatch(t *testing.T) {
	ctx := t.Context()
	var checks atomic.Int32
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/xsxk/xklc_list" || r.Method != "GET" {
			t.Error("unexpected portal request")
			w.WriteHeader(403)
			return
		}
		if checks.Add(1) == 1 {
			fmt.Fprint(w, "选课批次")
			return
		}
		w.WriteHeader(401)
	}))
	defer portal.Close()
	sock := filepath.Join(t.TempDir(), "clock.sock")
	listener, e := net.Listen("unix", sock)
	if e != nil {
		t.Fatal(e)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/calibrate" {
			t.Error("unexpected engine request")
			w.WriteHeader(403)
			return
		}
		fmt.Fprint(w, `{"server_offset_ms":-23000,"rtt_p50_us":2000,"rtt_p99_us":3000,"samples":35}`)
	})}
	go srv.Serve(listener)
	defer srv.Close()
	st, e := store.Open(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	v := auth.NewVault(rand.Text())
	cipher, e := v.Encrypt(rand.Text())
	if e != nil {
		t.Fatal(e)
	}
	if e := st.CreateUser(ctx, store.User{ID: "test", Username: "student", Role: "user"}); e != nil {
		t.Fatal(e)
	}
	if e := st.UpsertJwxtAccount(ctx, store.JwxtAccount{UserID: "test", StudentNo: "student", Status: "active", SessionCookieCiphertext: cipher}); e != nil {
		t.Fatal(e)
	}
	m := NewManager(st, v, jwxt.NewClient(portal.URL), engineclient.New(sock), telemetry.NewHub())
	// Host is ahead by 23s, leaving 13s of campus time until opening.
	cookie, _, err := m.scheduledChecks(ctx, "test", time.Now().Add(-10*time.Second))
	if cookie != "" || !errors.Is(err, jwxt.ErrSession) || checks.Load() != 2 {
		t.Fatalf("expected a blocked second check, checks=%d error=%v", checks.Load(), err)
	}
}

// An entrance can become available between the final login check and opening.
// The engine needs the remaining time to check eligibility and warm a socket.
func TestRoundAppearsDuringPreparation(t *testing.T) {
	for _, visible := range []time.Duration{-5 * time.Second, -1200 * time.Millisecond} {
		t.Run(visible.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				opens := time.Now().Add(12 * time.Second)
				calls := 0
				id, err := waitForRound(t.Context(), opens, func(context.Context) (string, error) {
					calls++
					if time.Since(opens) < visible {
						return "", jwxt.ErrNoRound
					}
					return "fourth", nil
				})
				if err != nil || id != "fourth" || time.Until(opens) < 500*time.Millisecond || calls > 14 {
					t.Fatalf("ready at %v, checks %d, error %v", time.Since(opens), calls, err)
				}
			})
		})
	}
}

func TestPrelockCannotDelayOpeningProbe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		opens := time.Now().Add(900 * time.Millisecond)
		n := 0
		id, err := waitForRound(t.Context(), opens, func(ctx context.Context) (string, error) {
			n++
			if n == 1 {
				<-ctx.Done()
				return "", ctx.Err()
			}
			if time.Since(opens) != 0 {
				t.Fatalf("late opening probe: %v", time.Since(opens))
			}
			return "ready", nil
		})
		if err != nil || id != "ready" || n != 2 {
			t.Fatalf("opening probe missed after slow GET: %d %v", n, err)
		}
	})
}

func TestSlightlyLateEntry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		opens := time.Now()
		_, err := waitForRound(t.Context(), opens, func(context.Context) (string, error) {
			if time.Since(opens) < 20*time.Millisecond {
				return "", jwxt.ErrNoRound
			}
			return "ready", nil
		})
		if err != nil || time.Since(opens) > 40*time.Millisecond {
			t.Fatalf("late entry detected at %v: %v", time.Since(opens), err)
		}
	})
}

// Delayed responses must not add a full RTT to each following check.
func TestRoundCadenceWithReadLatency(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		opens := time.Now()
		var probes []time.Duration
		id, err := waitForRound(t.Context(), opens, func(context.Context) (string, error) {
			probes = append(probes, time.Since(opens))
			time.Sleep(12 * time.Millisecond)
			if time.Since(opens) < 64*time.Second {
				return "", jwxt.ErrNoRound
			}
			return "fourth", nil
		})
		if err != nil || id != "fourth" || time.Since(opens) != 64*time.Second+72*time.Millisecond {
			t.Fatalf("unexpected cadence %v, checks=%d: %v", time.Since(opens), len(probes), err)
		}
		for i := 1; i < len(probes); i++ {
			if probes[i]-probes[i-1] < 40*time.Millisecond {
				t.Fatal("burst after slow response")
			}
		}
	})
}

// Check off-grid publication on both sides of the school deadline. Even a
// non-zero RTT must not accumulate across a series of missed checks.
func TestOpeningWindowDiscovery(t *testing.T) {
	for _, offset := range []int{-1713, -1261, -435, -85, 0, 25, 88, 321, 678, 1377, 1921} {
		t.Run(fmt.Sprintf("%+dms", offset), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				opens := time.Now().Add(12 * time.Second)
				published := opens.Add(time.Duration(offset) * time.Millisecond)
				var found time.Time
				_, err := waitForRound(t.Context(), opens, func(ctx context.Context) (string, error) {
					at := time.Now()
					time.Sleep(9 * time.Millisecond)
					if at.Before(published) {
						return "", jwxt.ErrNoRound
					}
					found = at
					return "round", nil
				})
				if err != nil || found.Sub(published) > 90*time.Millisecond {
					t.Fatalf("published T%+dms; wait %v, error %v", offset, found.Sub(published), err)
				}
			})
		})
	}
}
