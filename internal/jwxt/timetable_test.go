package jwxt

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTimetableSnapshot(t *testing.T) {
	b, e := os.ReadFile(filepath.Join("testdata", "comeXkjglb-live.fixture"))
	if e != nil {
		t.Fatal(e)
	}
	rows, e := parseResults(string(b))
	if e != nil || len(rows) != 6 {
		t.Fatalf("expected six courses: %v (%d)", e, len(rows))
	}
	if rows[0].ClassID == "" || !strings.Contains(rows[0].ScheduleRaw, "\n1-16双周") || !strings.Contains(rows[0].Room, "\n") || rows[1].ScheduleRaw != "6,8,11,13周 星期二 7-8节" || rows[5].ScheduleRaw != "" {
		t.Fatal("lost IDs, separate meetings, irregular weeks or unscheduled course")
	}
}

func TestTimetableUnrecognizedAndEmpty(t *testing.T) {
	const head = "<table><tr><th>上课时间</th><th>课程名</th><th>课程号</th></tr>"
	rows, e := parseResults(head + "</table>")
	if e != nil || rows == nil || len(rows) != 0 {
		t.Fatal("expected recognized empty table")
	}
	rows, e = parseResults(head + "<tr><td></td><td>实践课</td><td>AB</td></tr></table>")
	if e != nil || len(rows) != 1 || rows[0].ClassID != "" || rows[0].CourseName != "实践课" {
		t.Fatal("missing withdrawal link must not hide a course")
	}
	for _, body := range []string{"<html>error</html>", head + "<tr><td>数据不完整</td></tr></table>"} {
		if _, err := parseResults(body); err == nil {
			t.Fatal("unexpected page treated as empty timetable")
		}
	}
}

func TestTimetableReadOnlyContext(t *testing.T) {
	id := strings.Repeat("A", 32)
	session := rand.Text()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ck, e := r.Cookie("JSESSIONID")
		if e != nil || ck.Value != session || r.Method != "GET" {
			t.Error("wrong identity or non-read request")
			return
		}
		switch r.URL.Path {
		case resultsPath:
			if strings.HasSuffix(r.Referer(), indexPath(id)) {
				fmt.Fprint(w, "<table><tr><th>课程号</th><th>课程名</th><th>上课时间</th></tr></table>")
			} else {
				fmt.Fprint(w, "missing context")
			}
		case listPath:
			fmt.Fprint(w, roundLink(id))
		case "/xsxk/xsxk_index":
			fmt.Fprint(w, "选课结果查看及退选")
		default:
			t.Error("unexpected request")
		}
	}))
	defer srv.Close()
	if _, e := NewClient(srv.URL).Timetable(context.Background(), session); e != nil {
		t.Fatal(e)
	}
	expired := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "LoginToXkLdap") }))
	defer expired.Close()
	if _, e := NewClient(expired.URL).Timetable(context.Background(), session); !errors.Is(e, ErrSession) {
		t.Fatal("login page should not erase timetable")
	}
}
