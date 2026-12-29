package oms

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"socl-x/internal/jwxt"
	"socl-x/internal/store"
	"testing"
	"time"
)

func TestSlowAlternativeCannotBlockFirstChoice(t *testing.T) {
	slow := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("expected read-only check")
		}
		switch r.URL.Query().Get("jx0404id") {
		case "slow":
			close(slow)
			<-r.Context().Done()
			return
		case "first":
			<-slow
		case "invalid":
			fmt.Fprint(w, `{"status":1}`)
			return
		}
		fmt.Fprint(w, `{"status":0}`)
	}))
	defer server.Close()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := NewManager(db, nil, jwxt.NewClient(server.URL), nil, nil)
	ordered := []groupOrder{{key: "main", items: []store.JobTarget{{ClassID: "first"}, {ClassID: "slow"}}}, {key: "other", items: []store.JobTarget{{ClassID: "invalid"}}}}
	start := time.Now()
	groups, err := m.checkGroups(t.Context(), rand.Text(), "", ordered, start)
	if err != nil || len(groups) != 1 || len(groups[0].Candidates) != 1 || groups[0].Candidates[0].ClassID != "first" || time.Since(start) > time.Second {
		t.Fatalf("wrong eligibility gate: %v %v", groups, err)
	}
	t.Logf("slow alternative isolated in %s", time.Since(start))
}
