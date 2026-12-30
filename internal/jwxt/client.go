package jwxt

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"
)

// CourseRow is a pure protocol record returned by SyncCourses and ImportReconCSV.
type CourseRow struct {
	Category     string
	Endpoint     string
	CourseCode   string
	CourseName   string
	Teacher      string
	ScheduleRaw  string
	Room         string
	Campus       string
	Credits      string
	CreditsNum   float64
	Module       string
	CourseType   string
	Capacity     int
	Seats        int
	ConflictText string
	ClassID      string
	ObservedAt   int64
}

type Client struct {
	BaseURL string
	http    *http.Client
	sf      singleflight.Group

	ocrPython  string
	ocrTimeout time.Duration
}

func NewClient(baseURL string) *Client {
	ocrTimeout := 6 * time.Second
	if raw := os.Getenv("GDUFE_OCR_TIMEOUT_MS"); raw != "" {
		if ms, err := strconv.Atoi(raw); err == nil && ms >= 500 && ms <= 30000 {
			ocrTimeout = time.Duration(ms) * time.Millisecond
		}
	}
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		ocrPython:  os.Getenv("GDUFE_OCR_PYTHON"),
		ocrTimeout: ocrTimeout,
		http: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				Proxy:               nil, // Campus direct link; never use HTTP_PROXY/HTTPS_PROXY
				MaxIdleConns:        20,
				MaxIdleConnsPerHost: 20,
				IdleConnTimeout:     45 * time.Second,
				DisableCompression:  true,
			},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *Client) FetchCaptcha(ctx context.Context) (tempSession string, img []byte, contentType string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/verifycode.servlet", nil)
	if err != nil {
		return "", nil, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", nil, "", err
	}
	defer resp.Body.Close()

	for _, ck := range resp.Cookies() {
		if ck.Name == "JSESSIONID" && ck.Value != "" {
			tempSession = ck.Value
			break
		}
	}
	img, err = io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", nil, "", err
	}
	contentType = resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "image/jpeg"
	}
	return tempSession, img, contentType, nil
}

func (c *Client) Login(ctx context.Context, tempSession, studentNo, password, captcha string) (string, error) {
	form := url.Values{
		"USERNAME":   {studentNo},
		"PASSWORD":   {password},
		"RANDOMCODE": {captcha},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/xk/LoginToXkLdap", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	if tempSession != "" {
		req.Header.Set("Cookie", "JSESSIONID="+tempSession)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden {
		return "", ErrLoginBlocked
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	text := string(body)

	liveCookie := tempSession
	for _, ck := range resp.Cookies() {
		if ck.Name == "JSESSIONID" && ck.Value != "" {
			liveCookie = ck.Value
		}
	}
	loc := resp.Header.Get("Location")
	if resp.StatusCode == http.StatusFound && strings.Contains(loc, "xsMain") {
		return liveCookie, nil
	}
	if strings.Contains(text, "验证码错误") {
		return "", errors.New("验证码错误")
	}
	if strings.Contains(text, "用户名或密码错误") || strings.Contains(text, "密码错误") {
		return "", ErrCredentials
	}
	if strings.Contains(text, "锁定") || strings.Contains(text, "用户被禁用") || strings.Contains(text, "账号已禁用") || strings.Contains(text, "用户不存在") {
		return "", ErrLoginBlocked
	}
	if ok, _ := c.CheckSession(ctx, liveCookie); ok {
		return liveCookie, nil
	}
	return "", fmt.Errorf("登录失败 (HTTP %d)", resp.StatusCode)
}

var (
	nameAndIDRe = regexp.MustCompile(`([\p{Han}·]{2,10})\s*[（(](\d{6,16})[)）]`)
	nameLabelRe = regexp.MustCompile(`姓名[：:]\s*([\p{Han}·]{2,10})`)
)

func (c *Client) FetchStudentProfile(ctx context.Context, cookie string) (studentNo, realName string) {
	if cookie == "" {
		return "", ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/framework/xsMain.jsp", nil)
	if err != nil {
		return "", ""
	}
	req.Header.Set("Cookie", "JSESSIONID="+cookie)
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", ""
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	text := string(body)
	if m := nameAndIDRe.FindStringSubmatch(text); len(m) >= 3 {
		return m[2], m[1]
	}
	if m := nameLabelRe.FindStringSubmatch(text); len(m) >= 2 {
		return "", m[1]
	}
	return "", ""
}

var ErrCredentials = errors.New("学号或密码错误")
var ErrLoginBlocked = errors.New("账号已锁定、禁用或不存在")

func (c *Client) CheckSession(ctx context.Context, cookie string) (bool, string) {
	if err := c.VerifySession(ctx, cookie); err != nil {
		return false, err.Error()
	}
	return true, "会话有效"
}

func (c *Client) VerifySession(ctx context.Context, cookie string) error {
	body, err := c.selectionGET(ctx, cookie, listPath, "/framework/xsMain.jsp", false)
	if err != nil {
		return err
	}
	if !strings.Contains(body, "tbKxkc") && !strings.Contains(body, "xsxk_index") && !strings.Contains(body, "选课批次") && !(strings.Contains(body, "选课开始时间") && strings.Contains(body, "选课结束时间")) {
		return errors.New("无法识别教务批次列表")
	}
	return nil
}

type listEndpoint struct {
	Category string
	Path     string
	Oper     string
}

var endpoints = []listEndpoint{
	{Category: "学科基础/专业必修", Path: "/xsxkkc/xsxkBxxk", Oper: "bxxkOper"},
	{Category: "专业选修课", Path: "/xsxkkc/xsxkXxxk", Oper: "xxxkOper"},
	{Category: "通识课", Path: "/xsxkkc/xsxkGgxxkxk?kcxx=&skls=&skxq=&skjc=&sfym=false&sfct=false&szjylb=undefined&xq=&szkclb=", Oper: "ggxxkxkOper"},
	{Category: "专业内计划课", Path: "/xsxkkc/xsxkBxqjhxk?kcxx=&skls=&skxq=&skjc=&sfym=false&sfct=false", Oper: "bxqjhxkOper"},
	{Category: "专业内跨年级课", Path: "/xsxkkc/xsxkKnjxk?kcxx=&skls=&skxq=&skjc=&sfym=false&sfct=false", Oper: "knjxkOper"},
}

type dataTablesResp struct {
	ITotalRecords int `json:"iTotalRecords"`
	AAData        []struct {
		Kch      string `json:"kch"`
		Kcmc     string `json:"kcmc"`
		Skls     string `json:"skls"`
		Sksj     string `json:"sksj"`
		Skdd     string `json:"skdd"`
		Xxrs     any    `json:"xxrs"`
		Syrs     any    `json:"syrs"`
		Ctsm     string `json:"ctsm"`
		Jx0404id string `json:"jx0404id"`
		Xqid     any    `json:"xqid"`
		Xf       any    `json:"xf"`
		Kcmbmc   string `json:"kcmbmc"`
		Szkcflmc string `json:"szkcflmc"`
	} `json:"aaData"`
}

var campusNames = map[string]string{
	"1": "广州校区",
	"2": "佛山校区",
	"3": "广东轻工职业技术学院",
	"4": "东莞职业技术学院",
	"5": "广东科学技术职业学院",
	"6": "广东工贸职业技术学院",
	"7": "广东食品药品职业学院",
	"8": "广东水利电力职业技术学院",
}

func catalogNumber(value any) (string, float64) {
	var n float64
	switch v := value.(type) {
	case float64:
		n = v
	case string:
		var err error
		n, err = strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return "", 0
		}
	default:
		return "", 0
	}
	if n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return "", 0
	}
	return strconv.FormatFloat(n, 'f', -1, 64), n
}

func anyToInt(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		return n
	default:
		return 0
	}
}

func (c *Client) SyncCourses(ctx context.Context, key, cookie string) ([]CourseRow, error) {
	v, err, _ := c.sf.Do(key, func() (any, error) {
		if _, err := c.enterSelectionContext(ctx, cookie, time.Now()); err != nil {
			return nil, err
		}
		var all []CourseRow
		now := time.Now().UnixMilli()
		for _, ep := range endpoints {
			start := 0
			const pageSize = 100
			for {
				form := url.Values{
					"sEcho":          {"1"},
					"iDisplayStart":  {strconv.Itoa(start)},
					"iDisplayLength": {strconv.Itoa(pageSize)},
				}
				req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+ep.Path, strings.NewReader(form.Encode()))
				if err != nil {
					return nil, err
				}
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
				req.Header.Set("Cookie", "JSESSIONID="+cookie)
				req.Header.Set("User-Agent", "Mozilla/5.0")
				resp, err := c.http.Do(req)
				if err != nil {
					if ctx.Err() != nil {
						return nil, ctx.Err()
					}
					return nil, ErrPortalTemporary
				}
				body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
				resp.Body.Close()
				if readErr != nil {
					return nil, ErrPortalTemporary
				}
				if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode/100 == 3 {
					return nil, ErrSession
				}
				if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden {
					return nil, ErrPortalDenied
				}
				if resp.StatusCode != http.StatusOK {
					return nil, ErrPortalTemporary
				}
				sBody := string(body)
				if strings.Contains(sBody, "LoginToXkLdap") || strings.Contains(sBody, "SafeCodeImg") || strings.Contains(sBody, "请先登录") || strings.Contains(sBody, "会话已过期") {
					return nil, ErrSession
				}
				var dt dataTablesResp
				if err := json.Unmarshal(body, &dt); err != nil {
					return nil, fmt.Errorf("课程列表解析失败 (%s): %w", ep.Oper, err)
				}
				for _, row := range dt.AAData {
					if row.Jx0404id == "" {
						continue
					}
					xqStr, _ := catalogNumber(row.Xqid)
					xfStr, xfNum := catalogNumber(row.Xf)
					all = append(all, CourseRow{
						Category:     ep.Category,
						Endpoint:     ep.Oper,
						CourseCode:   row.Kch,
						CourseName:   row.Kcmc,
						Teacher:      strings.TrimSuffix(row.Skls, ","),
						ScheduleRaw:  row.Sksj,
						Room:         row.Skdd,
						Campus:       campusNames[xqStr],
						Credits:      xfStr,
						CreditsNum:   xfNum,
						Module:       strings.TrimSpace(row.Kcmbmc),
						CourseType:   strings.TrimSpace(row.Szkcflmc),
						Capacity:     anyToInt(row.Xxrs),
						Seats:        anyToInt(row.Syrs),
						ConflictText: row.Ctsm,
						ClassID:      row.Jx0404id,
						ObservedAt:   now,
					})
				}
				start += len(dt.AAData)
				if len(dt.AAData) == 0 || start >= dt.ITotalRecords {
					break
				}
			}
		}
		return all, nil
	})
	if err != nil {
		return nil, err
	}
	return v.([]CourseRow), nil
}

func categoryToEndpoint(category string) string {
	switch {
	case strings.Contains(category, "通识"):
		return "ggxxkxkOper"
	case strings.Contains(category, "专业选修"):
		return "xxxkOper"
	case strings.Contains(category, "计划"):
		return "bxqjhxkOper"
	case strings.Contains(category, "跨年级"):
		return "knjxkOper"
	default:
		return "bxxkOper"
	}
}

func ImportReconCSV(path string) ([]CourseRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) <= 1 {
		return nil, nil
	}
	now := time.Now().UnixMilli()
	out := make([]CourseRow, 0, len(rows)-1)
	for _, row := range rows[1:] {
		if len(row) < 10 {
			continue
		}
		capN, _ := strconv.Atoi(row[6])
		seatN, _ := strconv.Atoi(row[7])
		out = append(out, CourseRow{
			Category:     row[0],
			Endpoint:     categoryToEndpoint(row[0]),
			CourseCode:   row[1],
			CourseName:   row[2],
			Teacher:      strings.TrimSuffix(row[3], ","),
			ScheduleRaw:  row[4],
			Room:         row[5],
			Capacity:     capN,
			Seats:        seatN,
			ConflictText: row[8],
			ClassID:      row[9],
			ObservedAt:   now,
		})
	}
	return out, nil
}
