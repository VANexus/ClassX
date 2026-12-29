package store

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestConcurrentClaims(t *testing.T) {
	ctx := t.Context()
	st, e := Open(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	if e = st.CreateUser(ctx, User{ID: "student", Username: "student", Role: "user"}); e != nil {
		t.Fatal(e)
	}
	if e = st.CreateJob(ctx, Job{ID: "job", UserID: "student", Mode: "watch", Status: "armed"}, []JobTarget{{ID: "target", ClassID: "mock"}}); e != nil {
		t.Fatal(e)
	}
	j, e := st.GetJob(ctx, "student", "job")
	if e != nil {
		t.Fatal(e)
	}
	var won atomic.Int32
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			var ok bool
			var err error
			if i%2 == 0 {
				ok, err = st.ClaimJob(ctx, j.ID)
			} else {
				ok, err = st.ClaimImmediate(ctx, *j)
			}
			if err != nil {
				t.Error(err)
			}
			if ok {
				won.Add(1)
			}
		})
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Fatalf("claims: %d", won.Load())
	}
	if e = st.AddJobEvent(ctx, JobEvent{JobID: j.ID, Stage: "dispatch", AtMS: time.Now().UnixMilli()}); e != nil {
		t.Fatal(e)
	}
	if e = st.UpdateJobStatus(ctx, j.ID, "failed", "unknown"); e != nil {
		t.Fatal(e)
	}
	j, e = st.GetJob(ctx, "student", "job")
	if e != nil {
		t.Fatal(e)
	}
	if ok, err := st.ClaimImmediate(ctx, *j); ok || err != nil {
		t.Fatal("unknown dispatch was replayed")
	}
}
