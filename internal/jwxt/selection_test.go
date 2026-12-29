package jwxt

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBatchTemporaryErrors(t *testing.T) {
	for _, tc := range []struct {
		status     int
		retryAfter string
		retry      bool
	}{
		{502, "", true}, {503, "", true}, {504, "", true},
		{503, "120", false}, {429, "", false}, {403, "", false}, {401, "", false},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if tc.retryAfter != "" {
				w.Header().Set("Retry-After", tc.retryAfter)
			}
			w.WriteHeader(tc.status)
		}))
		_, err := NewClient(server.URL).PrepareScheduledSubmission(t.Context(), rand.Text(), time.Now(), RoundRequirement{Number: 3})
		server.Close()
		if err == nil || errors.Is(err, ErrPortalTemporary) != tc.retry {
			t.Errorf("HTTP %d retry-after=%q misclassified: %v", tc.status, tc.retryAfter, err)
		}
	}
}

func roundLink(id string) string {
	return fmt.Sprintf(`<a href="/jsxsd/xsxk/xsxk_index?jx0502zbid=%s">进入选课</a>`, id)
}
func TestRoundSelection(t *testing.T) {
	now := time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)
	a, b := strings.Repeat("a", 32), strings.Repeat("B", 32)
	table := `<table><tr><td>2026-12-24 09:00</td><td>2026-12-24 10:00</td><td>` + roundLink(a) + `</td></tr>
 <tr><td>2026-12-24 11:00</td><td>2026-12-24 12:00</td><td>` + roundLink(b) + `</td></tr></table>`
	for _, tc := range []struct{ name, html, want string }{
		{"active in China", table, b},
		{"repeat", roundLink(a) + roundLink(a), a},
		{"ambiguous", roundLink(a) + roundLink(b), ""},
		{"template", `<script>var link="xsxk_index?jx0502zbid=` + a + `";</script>`, ""},
		{"invalid", roundLink("short"), ""},
		{"empty", "<table></table>", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := selectRound(tc.html, now)
			if got != tc.want || (err == nil) != (tc.want != "") {
				t.Errorf("unexpected batch selection %q err=%v", got, err)
			}
		})
	}
}

func TestSelectionGate(t *testing.T) {
	id := strings.Repeat("c", 32)
	const goodIndex = `<a href="/jsxsd/xsxkjg/comeXkjglb">选课结果查看及退选</a>`
	const allow = "选课控制：只可选课"
	for _, tc := range []struct {
		name           string
		code           int
		index, control string
		ok             bool
	}{
		{"allowed", 200, goodIndex, allow, true},
		{"forbidden", 403, goodIndex, allow, false},
		{"redirect", 302, goodIndex, allow, false},
		{"login", 200, "LoginToXkLdap RANDOMCODE", allow, false},
		{"not open", 200, "当前未开放选课" + goodIndex, allow, false},
		{"illegal", 200, "非法访问" + goodIndex, allow, false},
		{"unexpected page", 200, "ok", allow, false},
		{"script only", 200, "<script>const path='comeXkjglb'</script>", allow, false},
		{"drop only", 200, goodIndex, "选课控制：只可退课", false},
		{"unknown control", 200, goodIndex, "未知", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := rand.Text()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ck, e := r.Cookie("JSESSIONID")
				if e != nil || ck.Value != session || r.Method != "GET" {
					t.Error("session or method mismatch")
					return
				}
				switch r.URL.Path {
				case listPath:
					fmt.Fprint(w, roundLink(id))
				case "/xsxk/xsxk_index":
					w.WriteHeader(tc.code)
					fmt.Fprint(w, tc.index)
				case "/xsxk/xklc_view":
					fmt.Fprint(w, tc.control)
				default:
					t.Error("unexpected request")
				}
			}))
			defer server.Close()
			got, e := NewClient(server.URL).PrepareSubmission(context.Background(), session, time.Now())
			if (e == nil) != tc.ok || (tc.ok && got != id) {
				t.Fatalf("unexpected gate result: %v", e)
			}
		})
	}
}

func TestCheckCandidate(t *testing.T) {
	for _, tc := range []struct {
		campus, grade string
		want          int
	}{
		{`{"status":0}`, `{"status":"0"}`, 1},
		{`{"status":"0"}`, `{"status":2}`, 2},
		{`{"status":1}`, `{"status":0}`, 0},
		{`{"status":0}`, `{"status":1}`, 0},
		{`{"status":0}`, `{"status":3}`, 0},
		{`{"status":0}`, `{"success":true}`, 0},
		{`{"status":0}`, "<html>error</html>", 0},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("jx0404id") != "a&b" || r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
				t.Error("invalid candidate request")
			}
			if r.URL.Path == "/xsxkkc/checkXq" {
				fmt.Fprint(w, tc.campus)
			} else {
				fmt.Fprint(w, tc.grade)
			}
		}))
		got, err := NewClient(server.URL).CheckCandidate(context.Background(), rand.Text(), strings.Repeat("c", 32), "a&b")
		server.Close()
		if got != tc.want || (err == nil) != (tc.want > 0) {
			t.Fatalf("unexpected precheck result %d: %v", got, err)
		}
	}
}

func TestResultsReenterExactBatchAfterTemporaryFailure(t *testing.T) {
	id := strings.Repeat("d", 32)
	var entered atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("write request")
			return
		}
		switch r.URL.Path {
		case resultsPath:
			if !entered.Load() {
				w.WriteHeader(500)
				return
			}
			if !strings.HasSuffix(r.Referer(), indexPath(id)) {
				t.Error("wrong results referer")
			}
			fmt.Fprint(w, `<table><tr><th>课程号</th><th>课程名</th><th>上课时间</th></tr><tr><td>abc</td><td>测试课</td><td>周一</td><td><a onclick="xstkOper('same-class')">退课</a></td></tr></table>`)
		case "/xsxk/xsxk_index":
			if r.URL.Query().Get("jx0502zbid") != id {
				t.Error("wrong round")
			}
			entered.Store(true)
		default:
			t.Error("unexpected endpoint")
		}
	}))
	defer server.Close()
	rows, e := NewClient(server.URL).ReadResults(t.Context(), rand.Text(), id)
	if e != nil || len(rows) != 1 || rows[0].ClassID != "same-class" {
		t.Fatal("result mismatch")
	}
}
