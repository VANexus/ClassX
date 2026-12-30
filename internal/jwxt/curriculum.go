package jwxt

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const curriculumPath = "/pyfa/pyfazd_query"
const trainingMenuPath = "/jsxx/jsxx_query?Ves632DSdyV=NEW_XSD_PYGL"

var fallbackProgressPaths = []string{
	"/pyfa/xyjdcx",
	"/xxwcqk/xxwcqkOnkcxz.do",
	"/pyfa/topyfaxs",
}

var (
	totalCreditsRe = regexp.MustCompile(`修满\s*(\d+(?:\.\d+)?)\s*学分`)
	moduleQuotaRe  = regexp.MustCompile(`(通识必修课|通识选修课|学科基础课|专业必修课|专业选修课)\s*(\d+(?:\.\d+)?)\s*学分`)
	subModMinRe    = regexp.MustCompile(`其中\s*([^\s，。；、]+?)模块至少修读\s*(\d+(?:\.\d+)?)\s*学分`)
	semNumRe       = regexp.MustCompile(`\d+`)
	progressKw     = []string{"学业进度", "学习完成", "教学计划完成", "毕业审核"}
)

type SemesterCreditRow struct {
	Category string             `bson:"category" json:"category"`
	Nature   string             `bson:"nature" json:"nature"`
	BySem    map[string]float64 `bson:"by_sem" json:"bySem"`
	Total    float64            `bson:"total" json:"total"`
}

type ModuleConstraint struct {
	ParentCategory string  `bson:"parent_category" json:"parentCategory"`
	Module         string  `bson:"module" json:"module"`
	MinCredits     float64 `bson:"min_credits" json:"minCredits"`
}

type PlanCourse struct {
	Category           string  `bson:"category" json:"category"`
	Nature             string  `bson:"nature" json:"nature"`
	Module             string  `bson:"module" json:"module"`
	CourseCode         string  `bson:"course_code" json:"courseCode"`
	CourseName         string  `bson:"course_name" json:"courseName"`
	Credits            float64 `bson:"credits" json:"credits"`
	SuggestedSemesters []int   `bson:"suggested_semesters" json:"suggestedSemesters"`
	MinorApplicable    bool    `bson:"minor_applicable" json:"minorApplicable"`
	ExamMode           string  `bson:"exam_mode" json:"examMode"`
}

type ParsedCurriculumPlan struct {
	PlanTitle          string              `bson:"plan_title" json:"planTitle"`
	College            string              `bson:"college" json:"college"`
	TotalRequired      float64             `bson:"total_required" json:"totalRequired"`
	CategoryTargets    map[string]float64  `bson:"category_targets" json:"categoryTargets"`
	SubModuleRules     []ModuleConstraint  `bson:"sub_module_rules" json:"subModuleRules"`
	SemesterCredits    []SemesterCreditRow `bson:"semester_credits" json:"semesterCredits"`
	Courses            []PlanCourse        `bson:"courses" json:"courses"`
}

type ProgressCourse struct {
	Section            string  `bson:"section" json:"section"`
	Module             string  `bson:"module" json:"module"`
	Nature             string  `bson:"nature" json:"nature"`
	CourseCode         string  `bson:"course_code" json:"courseCode"`
	CourseName         string  `bson:"course_name" json:"courseName"`
	Credits            float64 `bson:"credits" json:"credits"`
	SuggestedSemesters []int   `bson:"suggested_semesters" json:"suggestedSemesters"`
	ModuleRequired     float64 `bson:"module_required" json:"moduleRequired"`
	EarnedCredits      float64 `bson:"earned_credits" json:"earnedCredits"`
	Passed             bool    `bson:"passed" json:"passed"`
}

type ProgressSection struct {
	Title         string           `bson:"title" json:"title"`
	TargetCredits float64          `bson:"target_credits" json:"targetCredits"`
	EarnedCredits float64          `bson:"earned_credits" json:"earnedCredits"`
	Courses       []ProgressCourse `bson:"courses" json:"courses"`
}

type ParsedAcademicProgress struct {
	Sections      []ProgressSection `bson:"sections" json:"sections"`
	EarnedTotal   float64           `bson:"earned_total" json:"earnedTotal"`
	PassedByCode  map[string]float64 `bson:"passed_by_code" json:"passedByCode"`
	PassedByName  map[string]float64 `bson:"passed_by_name" json:"passedByName"`
}

func (c *Client) FetchCurriculumPlan(ctx context.Context, cookie string) (*ParsedCurriculumPlan, []byte, error) {
	body, err := c.selectionGET(ctx, cookie, curriculumPath, "/framework/xsMain.jsp", false)
	if err != nil {
		return nil, nil, err
	}
	plan, err := ParseCurriculumHTML([]byte(body))
	if err != nil {
		return nil, nil, err
	}
	return plan, []byte(body), nil
}

func (c *Client) FetchAcademicProgress(ctx context.Context, cookie, overridePath string) (*ParsedAcademicProgress, []byte, error) {
	candidates := make([]string, 0, 6)
	if overridePath != "" {
		candidates = append(candidates, normalizeJWXTPath(overridePath))
	}
	// Discover path from training management menu dynamically.
	if menuBody, err := c.selectionGET(ctx, cookie, trainingMenuPath, "/framework/xsMain.jsp", false); err == nil {
		if discovered := discoverProgressPath([]byte(menuBody)); discovered != "" {
			candidates = append(candidates, discovered)
		}
	} else if errors.Is(err, ErrSession) || errors.Is(err, ErrPortalDenied) {
		return nil, nil, err
	}
	candidates = append(candidates, fallbackProgressPaths...)

	seen := map[string]bool{}
	var lastErr error
	for _, p := range candidates {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		body, err := c.selectionGET(ctx, cookie, p, "/framework/xsMain.jsp", false)
		if err != nil {
			if errors.Is(err, ErrSession) || errors.Is(err, ErrPortalDenied) || ctx.Err() != nil {
				return nil, nil, err
			}
			lastErr = err
			continue
		}
		prog, err := ParseAcademicProgressHTML([]byte(body))
		if err == nil && len(prog.Sections) > 0 {
			return prog, []byte(body), nil
		}
		if err != nil {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = errors.New("未发现可用的学业进度查询入口")
	}
	return nil, nil, lastErr
}

func normalizeJWXTPath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		if u, err := url.Parse(s); err == nil {
			s = u.RequestURI()
		}
	}
	s = strings.TrimPrefix(s, "/jsxsd")
	if !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	return s
}

func discoverProgressPath(menuHTML []byte) string {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(menuHTML))
	if err != nil {
		return ""
	}
	found := ""
	doc.Find("a[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		text := strings.TrimSpace(a.Text())
		href, ok := a.Attr("href")
		if !ok || href == "" || strings.HasPrefix(href, "javascript:") {
			return true
		}
		for _, kw := range progressKw {
			if strings.Contains(text, kw) {
				found = normalizeJWXTPath(href)
				return false
			}
		}
		return true
	})
	return found
}

func cleanText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func parseFloatLoose(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func parseSemesters(s string) []int {
	matches := semNumRe.FindAllString(s, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]int, 0, len(matches))
	seen := map[int]bool{}
	for _, m := range matches {
		n, err := strconv.Atoi(m)
		if err == nil && n >= 1 && n <= 10 && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

type pendingCell struct {
	text string
	left int
}

// expandTableGrid expands HTML rowspan/colspan into a clean rectangular string matrix.
func expandTableGrid(table *goquery.Selection) [][]string {
	var rows [][]string
	pending := map[int]pendingCell{}

	table.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		var cells []*goquery.Selection
		tr.Children().Each(func(_ int, ch *goquery.Selection) {
			if goquery.NodeName(ch) == "td" || goquery.NodeName(ch) == "th" {
				cells = append(cells, ch)
			}
		})
		if len(cells) == 0 && len(pending) == 0 {
			return
		}
		row := make([]string, 0, len(cells)+len(pending))
		col := 0
		ci := 0
		for ci < len(cells) || hasPendingAtOrAfter(pending, col) {
			if p, ok := pending[col]; ok {
				row = append(row, p.text)
				p.left--
				if p.left <= 0 {
					delete(pending, col)
				} else {
					pending[col] = p
				}
				col++
				continue
			}
			if ci >= len(cells) {
				row = append(row, "")
				col++
				continue
			}
			cell := cells[ci]
			ci++
			txt := cleanText(cell.Text())
			rs := parseSpan(cell.AttrOr("rowspan", "1"))
			cs := parseSpan(cell.AttrOr("colspan", "1"))
			for k := 0; k < cs; k++ {
				row = append(row, txt)
				if rs > 1 {
					pending[col+k] = pendingCell{text: txt, left: rs - 1}
				}
			}
			col += cs
		}
		rows = append(rows, row)
	})
	return rows
}

func hasPendingAtOrAfter(pending map[int]pendingCell, col int) bool {
	for k := range pending {
		if k >= col {
			return true
		}
	}
	return false
}

func parseSpan(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 {
		return 1
	}
	return n
}

// ParseCurriculumHTML parses StrongWisdom (湖南强智) /jsxsd/pyfa/pyfazd_query HTML.
func ParseCurriculumHTML(raw []byte) (*ParsedCurriculumPlan, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	plan := &ParsedCurriculumPlan{
		CategoryTargets: map[string]float64{},
	}
	plan.PlanTitle = cleanText(doc.Find("#tab1").Text())
	if nr := doc.Find("#nr tr").First(); nr.Length() > 0 {
		plan.College = cleanText(nr.Text())
	}

	fullText := cleanText(doc.Text())
	if m := totalCreditsRe.FindStringSubmatch(fullText); len(m) == 2 {
		plan.TotalRequired = parseFloatLoose(m[1])
	}
	for _, m := range moduleQuotaRe.FindAllStringSubmatch(fullText, -1) {
		val := parseFloatLoose(m[2])
		if val > 0 && plan.CategoryTargets[m[1]] == 0 {
			plan.CategoryTargets[m[1]] = val
		}
	}
	seenSub := map[string]bool{}
	for _, m := range subModMinRe.FindAllStringSubmatch(fullText, -1) {
		mod := strings.TrimSpace(m[1])
		val := parseFloatLoose(m[2])
		if mod != "" && val > 0 && !seenSub[mod] {
			seenSub[mod] = true
			plan.SubModuleRules = append(plan.SubModuleRules, ModuleConstraint{
				ParentCategory: "通识选修课",
				Module:         mod,
				MinCredits:     val,
			})
		}
	}

	// Parse first table.tableCss (semester credit summary).
	cssTables := doc.Find("table.tableCss")
	if cssTables.Length() > 0 {
		grid := expandTableGrid(cssTables.First())
		for _, r := range grid {
			if len(r) < 10 {
				continue
			}
			if strings.Contains(r[0], "课程类别") || r[0] == "1" {
				continue
			}
			if r[0] == "合计" || r[1] == "合计" {
				continue
			}
			bySem := make(map[string]float64, 8)
			sum := 0.0
			for s := 1; s <= 8 && s+1 < len(r); s++ {
				v := parseFloatLoose(r[s+1])
				bySem[strconv.Itoa(s)] = v
				sum += v
			}
			total := parseFloatLoose(r[len(r)-1])
			if total == 0 {
				total = sum
			}
			plan.SemesterCredits = append(plan.SemesterCredits, SemesterCreditRow{
				Category: r[0],
				Nature:   r[1],
				BySem:    bySem,
				Total:    total,
			})
		}
	}

	// Parse table#mxh (full teaching plan course list with rowspan inheritance).
	mxh := doc.Find("table#mxh")
	if mxh.Length() > 0 {
		grid := expandTableGrid(mxh)
		for _, r := range grid {
			if len(r) < 10 {
				continue
			}
			code := strings.TrimSpace(r[3])
			name := strings.TrimSpace(r[4])
			if code == "" || name == "" || strings.Contains(code, "课程") || strings.Contains(name, "课程名称") {
				continue
			}
			if strings.Contains(r[0], "合计") || strings.Contains(r[0], "总计") {
				continue
			}
			credits := parseFloatLoose(r[5])
			if credits == 0 {
				continue
			}
			semCol := ""
			minorCol := ""
			examCol := ""
			if len(r) >= 15 {
				semCol = r[12]
				minorCol = r[13]
				examCol = r[14]
			} else if len(r) >= 12 {
				semCol = r[len(r)-3]
				minorCol = r[len(r)-2]
				examCol = r[len(r)-1]
			}
			plan.Courses = append(plan.Courses, PlanCourse{
				Category:           r[0],
				Nature:             r[1],
				Module:             r[2],
				CourseCode:         code,
				CourseName:         name,
				Credits:            credits,
				SuggestedSemesters: parseSemesters(semCol),
				MinorApplicable:    strings.Contains(minorCol, "是"),
				ExamMode:           examCol,
			})
		}
	}

	if plan.PlanTitle == "" && len(plan.Courses) == 0 {
		return nil, errors.New("无法识别培养方案页面结构")
	}
	return plan, nil
}

// ParseAcademicProgressHTML parses StrongWisdom academic progress HTML into normalized sections.
func ParseAcademicProgressHTML(raw []byte) (*ParsedAcademicProgress, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	var tables [][][]string
	doc.Find("table").Each(func(_ int, t *goquery.Selection) {
		grid := expandTableGrid(t)
		if len(grid) > 0 {
			tables = append(tables, grid)
		}
	})
	return ParseAcademicProgressTables(tables)
}

// ParseAcademicProgressTables parses table matrices (used by both live HTML and recon/api/xyjdcx-live.json tests).
func ParseAcademicProgressTables(tables [][][]string) (*ParsedAcademicProgress, error) {
	prog := &ParsedAcademicProgress{
		PassedByCode: map[string]float64{},
		PassedByName: map[string]float64{},
	}
	for _, tbl := range tables {
		if len(tbl) < 3 {
			continue
		}
		headerIdx := -1
		cols := map[string]int{}
		for i := 0; i < min(len(tbl), 4); i++ {
			found := map[string]int{}
			for j, cell := range tbl[i] {
				h := cleanText(cell)
				if h != "" {
					found[h] = j
				}
			}
			_, okCode := found["课程代码"]
			_, okName := found["课程名称"]
			_, okEarned := found["已获学分"]
			if okCode && okName && okEarned {
				headerIdx = i
				cols = found
				break
			}
		}
		if headerIdx < 0 {
			continue
		}
		title := ""
		if headerIdx > 0 && len(tbl[0]) > 0 {
			title = cleanText(strings.Split(tbl[0][0], "\n")[0])
		}
		sec := ProgressSection{Title: title}
		get := func(r []string, key string) string {
			if idx, ok := cols[key]; ok && idx < len(r) {
				return cleanText(r[idx])
			}
			return ""
		}
		for i := headerIdx + 1; i < len(tbl); i++ {
			r := tbl[i]
			if len(r) == 0 {
				continue
			}
			first := cleanText(r[0])
			if first == "合计" || first == "小计" {
				if len(r) >= 3 {
					// Shapes like ["合计", "8", "4"] or ["合计", "", "4"]
					if len(r) == 3 {
						if t := parseFloatLoose(r[1]); t > sec.TargetCredits {
							sec.TargetCredits = t
						}
						if e := parseFloatLoose(r[2]); e > sec.EarnedCredits {
							sec.EarnedCredits = e
						}
					} else if idx, ok := cols["已获学分"]; ok && idx < len(r) {
						if e := parseFloatLoose(r[idx]); e > sec.EarnedCredits {
							sec.EarnedCredits = e
						}
					}
				}
				continue
			}
			code := get(r, "课程代码")
			name := get(r, "课程名称")
			if code == "" && name == "" {
				continue
			}
			credits := parseFloatLoose(get(r, "学分"))
			modReq := parseFloatLoose(get(r, "模块应修学分"))
			earned := parseFloatLoose(get(r, "已获学分"))
			if modReq > sec.TargetCredits && strings.Contains(title, "体育") {
				sec.TargetCredits = modReq
			}
			pc := ProgressCourse{
				Section:            title,
				Module:             get(r, "课程模块"),
				Nature:             get(r, "课程性质"),
				CourseCode:         code,
				CourseName:         name,
				Credits:            credits,
				SuggestedSemesters: parseSemesters(get(r, "建议修读学期")),
				ModuleRequired:     modReq,
				EarnedCredits:      earned,
				Passed:             earned > 0,
			}
			sec.Courses = append(sec.Courses, pc)
			if earned > 0 {
				if code != "" {
					prog.PassedByCode[code] = earned
				}
				if name != "" {
					prog.PassedByName[strings.TrimSpace(name)] = earned
				}
			}
		}
		if sec.EarnedCredits == 0 {
			for _, pc := range sec.Courses {
				sec.EarnedCredits += pc.EarnedCredits
			}
		}
		prog.EarnedTotal += sec.EarnedCredits
		prog.Sections = append(prog.Sections, sec)
	}
	if len(prog.Sections) == 0 {
		return nil, errors.New("未识别到学业进度表格")
	}
	return prog, nil
}
