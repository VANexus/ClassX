package jwxt

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// EnrolledCourse deliberately excludes the operation links from the result page.
// Some rows (e.g. courses without a withdrawal link) have no teaching class ID.
type EnrolledCourse struct {
	ClassID     string  `json:"classId"`
	CourseCode  string  `json:"courseCode"`
	CourseName  string  `json:"courseName"`
	Teacher     string  `json:"teacher"`
	ScheduleRaw string  `json:"scheduleRaw"`
	Room        string  `json:"room"`
	Credits     string  `json:"credits,omitempty"`
	CreditsNum  float64 `json:"creditsNum,omitempty"`
}

const resultsPath = "/xsxkjg/comeXkjglb"

var (
	resultID      = regexp.MustCompile(`xstkOper\(\s*['"]([a-zA-Z0-9_-]+)['"]`)
	errResultPage = errors.New("无法识别教务选课结果，请稍后刷新")
)

func (c *Client) Timetable(ctx context.Context, cookie string) ([]EnrolledCourse, error) {
	// Established sessions can show results even outside an open selection window.
	body, err := c.selectionGET(ctx, cookie, resultsPath, "/framework/xsMain.jsp", false)
	if err == nil {
		rows, parseErr := parseResults(body)
		if !errors.Is(parseErr, errResultPage) {
			return rows, parseErr
		}
	} else if errors.Is(err, ErrSession) || errors.Is(err, ErrPortalDenied) || ctx.Err() != nil {
		return nil, err
	}
	// Some sessions need the selection index before the result page is available.
	id, err := c.enterSelectionContext(ctx, cookie, time.Now())
	if err != nil {
		return nil, err
	}
	body, err = c.selectionGET(ctx, cookie, resultsPath, indexPath(id), false)
	if err != nil {
		return nil, err
	}
	return parseResults(body)
}

func cellText(cell *html.Node) string {
	var b strings.Builder
	for n := range cell.Descendants() {
		if n.Type == html.ElementNode && n.Data == "br" {
			b.WriteByte('\n')
		}
		if n.Type == html.TextNode && n.Parent.Data != "script" && n.Parent.Data != "style" {
			b.WriteString(strings.Join(strings.Fields(n.Data), " "))
		}
	}
	return strings.TrimSpace(b.String())
}

func parseResults(body string) ([]EnrolledCourse, error) {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return nil, errResultPage
	}
	for table := range doc.Descendants() {
		if table.Type != html.ElementNode || table.Data != "table" {
			continue
		}
		var columns map[string]int
		courses := []EnrolledCourse{}
		for row := range table.Descendants() {
			if row.Type != html.ElementNode || row.Data != "tr" {
				continue
			}
			var cells []string
			for cell := range row.ChildNodes() {
				if cell.Type == html.ElementNode && (cell.Data == "td" || cell.Data == "th") {
					cells = append(cells, cellText(cell))
				}
			}
			if len(cells) == 0 {
				continue
			}
			if columns == nil {
				names := map[string]int{}
				for i, v := range cells {
					names[v] = i
				}
				_, okName := names["课程名"]
				_, okCode := names["课程号"]
				_, okTime := names["上课时间"]
				if okName && okTime && okCode {
					columns = names
				}
				continue
			}
			if len(cells) == 1 && (strings.Contains(cells[0], "暂无数据") || strings.Contains(cells[0], "无记录") || strings.Contains(cells[0], "暂无选课")) {
				continue
			}
			get := func(key string) string {
				if i, ok := columns[key]; ok && i < len(cells) {
					return cells[i]
				}
				return ""
			}
			if get("课程名") == "" || get("课程号") == "" || columns["上课时间"] >= len(cells) {
				return nil, errors.New("教务课程数据不完整，请稍后刷新")
			}
			creditsStr, creditsNum := catalogNumber(get("学分"))
			course := EnrolledCourse{
				CourseCode:  get("课程号"),
				CourseName:  get("课程名"),
				Teacher:     strings.TrimRight(get("上课教师"), ",，"),
				ScheduleRaw: get("上课时间"),
				Room:        get("上课地点"),
				Credits:     creditsStr,
				CreditsNum:  creditsNum,
			}
			for el := range row.Descendants() {
				if el.Type != html.ElementNode {
					continue
				}
				for _, attr := range el.Attr {
					if attr.Key == "href" || attr.Key == "onclick" {
						if m := resultID.FindStringSubmatch(attr.Val); len(m) == 2 {
							course.ClassID = m[1]
						}
					}
				}
			}
			courses = append(courses, course)
		}
		if columns != nil {
			return courses, nil
		}
	}
	return nil, errResultPage
}

// ReadResults never enters a different selection window during reconciliation.
func (c *Client) ReadResults(ctx context.Context, cookie, batch string) ([]EnrolledCourse, error) {
	if !batchID.MatchString(batch) {
		return nil, ErrNoRound
	}
	body, err := c.selectionGET(ctx, cookie, resultsPath, indexPath(batch), false)
	if err == nil {
		rows, e := parseResults(body)
		if !errors.Is(e, errResultPage) {
			return rows, e
		}
	} else if errors.Is(err, ErrSession) || errors.Is(err, ErrPortalDenied) || ctx.Err() != nil {
		return nil, err
	}
	// Some live sessions return 500 until the selection index is re-entered.
	// Restore only the exact validated batch without touching any Oper link.
	if _, err = c.selectionGET(ctx, cookie, indexPath(batch), listPath, false); err != nil {
		return nil, err
	}
	body, err = c.selectionGET(ctx, cookie, resultsPath, indexPath(batch), false)
	if err != nil {
		return nil, err
	}
	return parseResults(body)
}
