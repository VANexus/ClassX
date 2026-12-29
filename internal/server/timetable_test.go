package server

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"socl-x/internal/auth"
	"socl-x/internal/jwxt"
	"socl-x/internal/store"
	"strings"
	"testing"
	"time"
)

func TestPrivateTimetables(t *testing.T) {
	ctx := context.Background()
	st, e := store.Open(filepath.Join(t.TempDir(), "timetable.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	v := auth.NewVault(rand.Text())
	sessions := map[string]string{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("JSESSIONID")
		if err != nil || r.URL.Path != "/xsxkjg/comeXkjglb" || sessions[cookie.Value] == "" {
			t.Error("wrong upstream request")
			return
		}
		fmt.Fprintf(w, "<table><tr><th>课程号</th><th>课程名</th><th>上课时间</th></tr><tr><td>AB</td><td>%s</td><td>周一 3-4节</td></tr></table>", sessions[cookie.Value])
	}))
	defer upstream.Close()
	h := New(st, auth.NewService(st, false), v, jwxt.NewClient(upstream.URL), nil, nil, nil, "", "").Handler()
	request := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/api/timetable?userId=other", nil)
		if token != "" {
			req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}
	if request("").Code != 401 {
		t.Fatal("anonymous access")
	}
	tokens := map[string]string{}
	for _, name := range []string{"first", "other"} {
		if err := st.CreateUser(ctx, store.User{ID: name, Username: name, Role: "user"}); err != nil {
			t.Fatal(err)
		}
		token := rand.Text()
		if err := st.CreateSession(ctx, token, name, time.Now().Add(time.Hour).UnixMilli()); err != nil {
			t.Fatal(err)
		}
		if request(token).Code != 409 {
			t.Fatal("unbound session must not expose data")
		}
		cookie := rand.Text()
		sessions[cookie] = name
		encrypted, err := v.Encrypt(cookie)
		if err != nil {
			t.Fatal(err)
		}
		if err = st.UpsertJwxtAccount(ctx, store.JwxtAccount{UserID: name, Status: "active", SessionCookieCiphertext: encrypted}); err != nil {
			t.Fatal(err)
		}
		tokens[name] = token
	}
	for name, token := range tokens {
		rr := request(token)
		if rr.Code != 200 || rr.Header().Get("Cache-Control") != "private, no-store" || !strings.Contains(rr.Body.String(), `"courseName":"`+name+`"`) {
			t.Error("incorrect timetable or cache isolation")
		}
		for cookie := range sessions {
			if strings.Contains(rr.Body.String(), cookie) {
				t.Fatal("session leaked")
			}
		}
	}
}
