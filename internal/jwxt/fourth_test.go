package jwxt

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

func TestFourthWindow(t *testing.T) {
	// Synthetic dates. The extra withdrawal columns must never supply the time.
	const headers = "<table><tr><th>学年学期</th><th>选课名称</th><th>选课开始时间</th><th>选课结束时间</th><th>退课开始时间</th><th>操作</th></tr>"
	row := func(term, name, start string) string {
		return fmt.Sprintf("<tr><td>%s</td><td>%s</td><td>%s</td><td>2027-03-09 18:00</td><td>2027-03-01 08:30</td><td></td></tr>", term, name, start)
	}
	at := time.Date(2026, 12, 28, 15, 0, 0, 0, campusTime)
	start := "2027-03-01 13:05"
	want := time.Date(2027, 3, 1, 13, 5, 0, 0, campusTime)
	valid := row(SelectionTerm, "第四轮选课", start)
	for _, tc := range []struct {
		name, rows   string
		has, invalid bool
	}{
		{"third", row(SelectionTerm, "第三轮选课", start), false, false},
		{"other term", row("2025-2026-2", "第四轮选课", start), false, false},
		{"withdrawal", row(SelectionTerm, "第四轮退课", start), false, false},
		{"pending", "", false, false},
		{"no entry link", valid, true, false},
		{"alternate spelling", row(SelectionTerm, "第 4 轮选课", start+":00"), true, false},
		{"ambiguous", valid + row(SelectionTerm, "第四轮选课", "2027-03-02 08:30"), false, true},
		{"missing", row(SelectionTerm, "第四轮选课", "待定"), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, _ := html.Parse(strings.NewReader(headers + tc.rows + "</table>"))
			got, e := fourthRound(doc, at)
			if (e != nil) != tc.invalid || (got.row != nil) != tc.has || tc.has && !got.start.Equal(want) {
				t.Fatalf("wrong window %v err=%v", got.start, e)
			}
			if tc.has {
				expired, e := fourthRound(doc, want.AddDate(0, 1, 0))
				if e != nil || expired.row != nil {
					t.Fatal("expired batch reused")
				}
			}
		})
	}
}

func TestThirdRoundOnlyAtPlannedTime(t *testing.T) {
	at := time.Date(2026, 12, 29, 12, 30, 0, 0, campusTime)
	const header = "<table><tr><th>学年学期</th><th>选课名称</th><th>选课开始时间</th><th>选课结束时间</th></tr>"
	const row = "<tr><td>2026-2027-2</td><td>第三轮选课</td><td>2026-12-29 12:30</td><td>2026-12-30 08:00</td></tr>"
	for _, tc := range []struct {
		body  string
		match bool
	}{
		{row, true}, {strings.Replace(row, "第三", "第四", 1), false},
		{strings.Replace(row, "第三轮选课", "第三轮退课", 1), false},
		{strings.Replace(row, "2026-2027-2", "2025-2026-2", 1), false},
		{strings.Replace(row, "12:30", "12:31", 1), false},
		{strings.ReplaceAll(strings.ReplaceAll(row, "12-29", "12-28"), "12-30", "12-29"), false},
	} {
		doc, _ := html.Parse(strings.NewReader(header + tc.body + "</table>"))
		win, e := findWindow(doc, at, 3, false, SelectionTerm)
		if e != nil || (win.row != nil) != tc.match {
			t.Fatalf("wrong third round match: %v", e)
		}
	}
}
