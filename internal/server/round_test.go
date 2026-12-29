package server

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"socl-x/internal/auth"
	"socl-x/internal/jwxt"
	"socl-x/internal/store"
)

func TestRoundSyncAndOverride(t *testing.T) {
	var published atomic.Bool
	loc := time.FixedZone("CST", 8*3600)
	start := time.Now().In(loc).Add(24 * time.Hour).Truncate(time.Minute)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/xsxk/xklc_list" {
			t.Error("not a list read")
			http.Error(w, "", 400)
			return
		}
		name := "第三轮选课"
		if published.Load() {
			name = "第四轮选课"
		}
		fmt.Fprintf(w, "<table><tr><th>学年学期</th><th>选课名称</th><th>选课开始时间</th><th>选课结束时间</th></tr><tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr></table>", jwxt.SelectionTerm, name, start.Format("2006-01-02 15:04"), start.Add(time.Hour).Format("2006-01-02 15:04"))
	}))
	defer mock.Close()
	st, e := store.Open(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	ctx := t.Context()
	v := auth.NewVault(rand.Text())
	s := &Server{store: st, vault: v, jwxt: jwxt.NewClient(mock.URL)}
	if e = st.CreateUser(ctx, store.User{ID: "a", Username: "a", Role: "admin"}); e != nil {
		t.Fatal(e)
	}
	ck, e := v.Encrypt(rand.Text())
	if e != nil {
		t.Fatal(e)
	}
	if e = st.UpsertJwxtAccount(ctx, store.JwxtAccount{UserID: "a", Status: "active", SessionCookieCiphertext: ck}); e != nil {
		t.Fatal(e)
	}
	check := func(mode string, want int64) {
		t.Helper()
		s.refreshRound(ctx, true)
		gs, e := st.GetGlobalSettings(ctx)
		if e != nil || gs.FireMode != mode || gs.FireAt != want || gs.RoundSyncError != "" {
			t.Fatalf("schedule: %+v err=%v", gs, e)
		}
	}
	save := func(body string) {
		t.Helper()
		w := httptest.NewRecorder()
		s.handleUpdateGlobalSettings(w, httptest.NewRequest("PUT", "/api/admin/settings", strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("save: %d", w.Code)
		}
	}
	check("auto", 0)
	published.Store(true)
	check("auto", start.UnixMilli())
	manual := start.Add(time.Minute).UnixMilli()
	save(fmt.Sprintf(`{"fireMode":"manual","fireAt":%d}`, manual))
	s.markCatalogSynced(ctx, time.Now().UnixMilli())
	check("manual", manual)
	published.Store(false)
	check("manual", manual)
	save(fmt.Sprintf(`{"fireMode":"auto","fireAt":%d}`, manual))
	check("auto", 0)
}

func TestChooseRoundAndNext(t *testing.T) {
	start := time.Now().In(time.FixedZone("CST", 8*3600)).Add(time.Hour).Truncate(time.Second)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<table><tr><th>学年学期</th><th>选课名称</th><th>选课开始时间</th><th>选课结束时间</th></tr>")
		for i, n := range []string{"二", "３", "4", "五"} {
			at := start.Add(time.Duration(i) * time.Hour)
			fmt.Fprintf(w, "<tr><td>%s</td><td>第 %s 轮选课</td><td>%s</td><td>%s</td></tr>", jwxt.SelectionTerm, n, at.Format("2006-01-02 15:04:05"), at.Add(time.Hour).Format("2006-01-02 15:04:05"))
		}
		fmt.Fprint(w, "</table>")
	}))
	defer mock.Close()
	ctx := t.Context()
	st, e := store.Open(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	v := auth.NewVault(rand.Text())
	s := &Server{store: st, vault: v, jwxt: jwxt.NewClient(mock.URL)}
	if e = st.CreateUser(ctx, store.User{ID: "a", Username: "a", Role: "admin"}); e != nil {
		t.Fatal(e)
	}
	ck, _ := v.Encrypt(rand.Text())
	if e = st.UpsertJwxtAccount(ctx, store.JwxtAccount{UserID: "a", Status: "active", SessionCookieCiphertext: ck}); e != nil {
		t.Fatal(e)
	}
	for _, num := range []int{2, 3, 4, 5, 0, 6} {
		w := httptest.NewRecorder()
		s.handleUpdateGlobalSettings(w, httptest.NewRequest("PUT", "/api/admin/settings", strings.NewReader(fmt.Sprintf(`{"fireMode":"auto","roundNumber":%d,"autoNext":%t}`, map[bool]int{true: 4, false: num}[num == 0], num == 0))))
		if num == 6 {
			if w.Code != 400 {
				t.Fatal("accepted sixth round")
			}
			continue
		}
		got, err := st.GetGlobalSettings(ctx)
		want := num
		if want == 0 {
			want = 2
		}
		if err != nil || w.Code != 200 || got.RoundNumber != want || got.AutoNext != (num == 0) || got.FireAt != start.Add(time.Duration(want-2)*time.Hour).UnixMilli() {
			t.Fatalf("selection %d: %+v %v", num, got, err)
		}
	}
}
