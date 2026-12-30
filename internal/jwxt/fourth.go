package jwxt

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// SelectionTerm is the default semester when callers leave term empty.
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

func windowEnd(raw string, end time.Time) time.Time {
	if len(raw) == 19 {
		return end.Add(time.Second)
	}
	return end.Add(time.Minute)
}

func fourthRound(doc *html.Node, at time.Time) (roundWindow, error) {
	return findWindow(doc, at, 4, true, SelectionTerm)
}

func findWindow(doc *html.Node, at time.Time, number int, includeFuture bool, term string) (roundWindow, error) {
	return matchWindow(doc, at, number, includeFuture, false, term)
}

func matchWindow(doc *html.Node, at time.Time, number int, includeFuture, next bool, term string) (roundWindow, error) {
	if term == "" {
		term = SelectionTerm
	}
	pattern := roundNames[number]
	if pattern == nil {
		return roundWindow{}, errRoundFormat
	}
	recognized := false
	var matches []roundWindow
	for table := range doc.Descendants() {
		if table.Type != html.ElementNode || table.Data != "table" {
			continue
		}
		var columns map[string]int
		for row := range table.Descendants() {
			if row.Type != html.ElementNode || row.Data != "tr" {
				continue
			}
			var cells []string
			for cell := row.FirstChild; cell != nil; cell = cell.NextSibling {
				if cell.Type == html.ElementNode && (cell.Data == "th" || cell.Data == "td") {
					cells = append(cells, pageText(cell))
				}
			}
			if len(cells) == 0 {
				continue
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
			if get("学年学期") != term || !pattern.MatchString(name) || (strings.Contains(name, "退课") && !strings.Contains(name, "选课")) {
				continue
			}
			startRaw, endRaw := get("选课开始时间"), get("选课结束时间")
			start, e1 := parseCampusTime(startRaw)
			end, e2 := parseCampusTime(endRaw)
			if e1 != nil || e2 != nil || !end.After(start) {
				return roundWindow{}, errRoundFormat
			}
			endBound := windowEnd(endRaw, end)
			if !at.Before(endBound) || (!includeFuture && at.Before(start)) {
				continue
			}
			if next && !start.After(at) {
				continue
			}
			matches = append(matches, roundWindow{row: row, start: start, end: end})
		}
	}
	if !recognized {
		return roundWindow{}, errRoundFormat
	}
	if len(matches) == 0 {
		return roundWindow{}, nil
	}
	// Order-independent selection & ambiguity detection:
	// pick the earliest window and fail if any other match overlaps it.
	best := matches[0]
	for _, m := range matches[1:] {
		if m.start.Before(best.start) {
			best = m
		}
	}
	for _, m := range matches {
		if m.row == best.row {
			continue
		}
		if !m.start.After(best.end) && !m.end.Before(best.start) {
			return roundWindow{}, errRoundFormat
		}
	}
	return best, nil
}

func (c *Client) PublishedRound(ctx context.Context, cookie string, number int, next bool, at time.Time, term ...string) (int, int64, error) {
	selectedTerm := SelectionTerm
	if len(term) > 0 && term[0] != "" {
		selectedTerm = term[0]
	}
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
		w, e := matchWindow(doc, at, n, true, next, selectedTerm)
		if e != nil {
			return 0, 0, e
		}
		if w.row == nil {
			continue
		}
		if selected != 0 && w.start.Equal(start) {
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
