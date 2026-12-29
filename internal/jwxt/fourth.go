package jwxt

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Only the published selection window for this term is eligible, never a
// withdrawal window or a similarly named batch from another semester.
const SelectionTerm = "2026-2027-2"

var roundNames = map[int]*regexp.Regexp{
	2: regexp.MustCompile(`第[二2２]轮`),
	3: regexp.MustCompile(`第[三3３]轮`),
	4: regexp.MustCompile(`第[四4４]轮`),
	5: regexp.MustCompile(`第[五5５]轮`),
}
var errRoundFormat = errors.New("无法确认选课时间，请核对教务批次列表")

type roundWindow struct {
	row        *html.Node
	start, end time.Time
}

func parseCampusTime(s string) (time.Time, error) {
	layout := "2006-01-02 15:04"
	if len(s) == 19 {
		layout += ":05"
	}
	return time.ParseInLocation(layout, s, campusTime)
}

func fourthRound(doc *html.Node, at time.Time) (roundWindow, error) {
	return findWindow(doc, at, 4, true)
}

// Schedule discovery includes unpublished-entry future windows. Submission
// only accepts a window containing the requested instant.
func findWindow(doc *html.Node, at time.Time, number int, includeFuture bool) (roundWindow, error) {
	return matchWindow(doc, at, number, includeFuture, false)
}

func matchWindow(doc *html.Node, at time.Time, number int, includeFuture, next bool) (roundWindow, error) {
	var result roundWindow
	pattern := roundNames[number]
	if pattern == nil {
		return result, errRoundFormat
	}
	recognized := false
	for table := range doc.Descendants() {
		if table.Type != html.ElementNode || table.Data != "table" {
			continue
		}
		var columns map[string]int
		for row := range table.Descendants() {
			if row.Data != "tr" {
				continue
			}
			var cells []string
			for cell := row.FirstChild; cell != nil; cell = cell.NextSibling {
				if cell.Data == "th" || cell.Data == "td" {
					cells = append(cells, pageText(cell))
				}
			}
			if columns == nil {
				cols := map[string]int{}
				for i, s := range cells {
					switch strings.ReplaceAll(s, " ", "") {
					case "学年学期", "选课名称", "选课开始时间", "选课结束时间":
						cols[strings.ReplaceAll(s, " ", "")] = i
					}
				}
				if len(cols) == 4 {
					columns = cols
					recognized = true
				}
				continue
			}
			get := func(key string) string {
				if i := columns[key]; i < len(cells) {
					return cells[i]
				}
				return ""
			}
			name := strings.ReplaceAll(get("选课名称"), " ", "")
			if get("学年学期") != SelectionTerm || !pattern.MatchString(name) || strings.Contains(name, "退课") && !strings.Contains(name, "选课") {
				continue
			}
			start, e1 := parseCampusTime(get("选课开始时间"))
			end, e2 := parseCampusTime(get("选课结束时间"))
			if e1 != nil || e2 != nil || !end.After(start) {
				return roundWindow{}, errRoundFormat
			}
			if at.After(end) || (!includeFuture && at.Before(start)) {
				continue
			}
			if next && !start.After(at) {
				continue
			}
			if includeFuture && result.row != nil && start.After(result.end) {
				continue
			}
			if result.row != nil && (!includeFuture || !end.Before(result.start)) {
				return roundWindow{}, errRoundFormat
			}
			result = roundWindow{row, start, end}
		}
	}
	if !recognized {
		return roundWindow{}, errRoundFormat
	}
	return result, nil
}

// The next-round setting chooses the earliest unambiguous future window.
// It never silently arms a task for an already open round.
func (c *Client) PublishedRound(ctx context.Context, cookie string, number int, next bool, at time.Time) (int, int64, error) {
	body, err := c.selectionGET(ctx, cookie, listPath, "/framework/xsMain.jsp", false)
	if err != nil {
		return 0, 0, err
	}
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return 0, 0, errRoundFormat
	}
	var selected int
	var start time.Time
	for n := 2; n <= 5; n++ {
		if !next && n != number {
			continue
		}
		w, e := matchWindow(doc, at, n, true, next)
		if e != nil {
			return 0, 0, e
		}
		if w.row == nil {
			continue
		}
		if w.start.Equal(start) {
			return 0, 0, errRoundFormat
		}
		if selected == 0 || w.start.Before(start) {
			selected, start = n, w.start
		}
	}
	if selected == 0 {
		return 0, 0, nil
	}
	return selected, start.UnixMilli(), nil
}

func (c *Client) FourthRoundStart(ctx context.Context, cookie string) (int64, error) {
	_, start, err := c.PublishedRound(ctx, cookie, 4, false, time.Now())
	return start, err
}
