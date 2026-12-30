package jwxt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

var (
	ErrNoRound         = errors.New("当前没有已开放的选课批次")
	ErrPortalDenied    = errors.New("教务限制访问，停止检查")
	ErrPortalTemporary = errors.New("教务预检请求暂时失败")
	ErrSession         = errors.New("教务会话失效，请重新登录")
	batchID            = regexp.MustCompile("^[0-9a-fA-F]{32}$")
	roundTime          = regexp.MustCompile(`\d{4}-\d\d-\d\d \d\d:\d\d(:\d\d)?`)
	campusTime         = time.FixedZone("CST", 8*3600)
)

const listPath = "/xsxk/xklc_list"

func indexPath(id string) string { return "/xsxk/xsxk_index?jx0502zbid=" + id }

// Only return local diagnostics. Response bodies and session values are private.
func (c *Client) selectionGET(ctx context.Context, cookie, path, referer string, ajax bool) (string, error) {
	ck := &http.Cookie{Name: "JSESSIONID", Value: cookie}
	if cookie == "" || ck.Valid() != nil {
		return "", ErrSession
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return "", errors.New("教务地址配置无效")
	}
	req.AddCookie(ck)
	req.Header.Set("Referer", c.BaseURL+referer)
	req.Header.Set("User-Agent", "Mozilla/5.0")
	if ajax {
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", ErrPortalTemporary
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode/100 == 3 {
		return "", ErrSession
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden || (resp.StatusCode != 200 && resp.Header.Get("Retry-After") != "") {
		return "", fmt.Errorf("%w (HTTP %d)", ErrPortalDenied, resp.StatusCode)
	}
	switch resp.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		if resp.Header.Get("Retry-After") == "" {
			return "", fmt.Errorf("%w (HTTP %d)", ErrPortalTemporary, resp.StatusCode)
		}
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("教务预检 HTTP %d", resp.StatusCode)
	}
	for _, v := range resp.Cookies() {
		if v.Name == ck.Name && v.Value != cookie {
			return "", ErrSession
		}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(b) > 1<<20 {
		return "", errors.New("批次或预检响应不完整")
	}
	s := string(b)
	if strings.Contains(s, "LoginToXkLdap") || strings.Contains(s, "SafeCodeImg") || strings.Contains(s, "请先登录") || strings.Contains(s, "重新登录") || strings.Contains(s, "登录超时") || strings.Contains(s, "登录失效") || strings.Contains(s, "会话已过期") {
		return "", ErrSession
	}
	if strings.Contains(s, "非法访问") {
		return "", ErrPortalDenied
	}
	return s, nil
}

func pageText(n *html.Node) string {
	var b strings.Builder
	for el := range n.Descendants() {
		if el.Type == html.TextNode && el.Parent.Data != "script" && el.Parent.Data != "style" {
			b.WriteString(el.Data)
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func activeRow(row *html.Node, now time.Time) bool {
	times := roundTime.FindAllString(pageText(row), -1)
	if len(times) == 0 {
		return true
	}
	if len(times) != 2 {
		return false
	}
	var bounds [2]time.Time
	for i, s := range times {
		t, e := parseCampusTime(s)
		if e != nil {
			return false
		}
		bounds[i] = t
	}
	endPrecision := time.Minute
	if len(times[1]) == 19 {
		endPrecision = time.Second
	}
	return !now.Before(bounds[0]) && now.Before(bounds[1].Add(endPrecision))
}

// Parse actual links, never JavaScript templates or an old cached batch ID.
func selectRound(body string, now time.Time) (string, error) {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return "", ErrNoRound
	}
	return linkedRound(doc, now)
}

func linkedRound(doc *html.Node, now time.Time) (string, error) {
	selected := ""
	for a := range doc.Descendants() {
		if a.Type != html.ElementNode || a.Data != "a" {
			continue
		}
		for _, attr := range a.Attr {
			if attr.Key != "href" {
				continue
			}
			u, e := url.Parse(attr.Val)
			if e != nil || (u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https") || !(strings.HasSuffix(u.Path, "/xsxk_index") || u.Path == "xsxk_index") {
				continue
			}
			ids := u.Query()["jx0502zbid"]
			if len(ids) != 1 || !batchID.MatchString(ids[0]) {
				continue
			}
			row := a.Parent
			for row != nil && row.Data != "tr" {
				row = row.Parent
			}
			if row != nil && row != doc && !activeRow(row, now) {
				continue
			}
			if selected != "" && selected != ids[0] {
				return "", errors.New("存在多个可用批次，无法确定选课批次")
			}
			selected = ids[0]
		}
	}
	if selected == "" {
		return "", ErrNoRound
	}
	return selected, nil
}

func (c *Client) enterSelectionContext(ctx context.Context, cookie string, at time.Time) (string, error) {
	return c.enterRound(ctx, cookie, at, RoundRequirement{})
}

type RoundRequirement struct {
	Number int
	Term   string
	// For a global automatic schedule the published start must still match.
	PublishedStart int64
}

func (c *Client) enterRound(ctx context.Context, cookie string, at time.Time, required RoundRequirement) (string, error) {
	list, err := c.selectionGET(ctx, cookie, listPath, "/framework/xsMain.jsp", false)
	if err != nil {
		return "", err
	}
	var id string
	if required.Number != 0 {
		doc, e := html.Parse(strings.NewReader(list))
		if e != nil {
			return "", errRoundFormat
		}
		window, e := findWindow(doc, at, required.Number, false, required.Term)
		if e != nil {
			return "", e
		}
		if window.row == nil || (required.PublishedStart != 0 && window.start.UnixMilli() != required.PublishedStart) {
			return "", ErrNoRound
		}
		id, err = linkedRound(window.row, at)
	} else {
		id, err = selectRound(list, at)
	}
	if err != nil {
		return "", err
	}
	body, err := c.selectionGET(ctx, cookie, indexPath(id), listPath, false)
	if err != nil {
		return "", err
	}
	if strings.Contains(body, "未开放选课") || strings.Contains(body, "选课未开放") {
		return "", ErrNoRound
	}
	doc, err := html.Parse(strings.NewReader(body))
	if err == nil {
		for el := range doc.Descendants() {
			if el.Type != html.ElementNode || el.Data != "a" {
				continue
			}
			for _, attr := range el.Attr {
				if attr.Key == "href" && strings.Contains(attr.Val, "comeXkjglb") {
					return id, nil
				}
			}
		}
		if strings.Contains(pageText(doc), "选课结果查看及退选") {
			return id, nil
		}
	}
	return "", errors.New("无法识别选课首页")
}

func (c *Client) PrepareSubmission(ctx context.Context, cookie string, at time.Time) (string, error) {
	return c.PrepareScheduledSubmission(ctx, cookie, at, RoundRequirement{})
}

func (c *Client) PrepareScheduledSubmission(ctx context.Context, cookie string, at time.Time, required RoundRequirement) (string, error) {
	id, err := c.enterRound(ctx, cookie, at, required)
	if err != nil {
		return "", err
	}
	rules, err := c.selectionGET(ctx, cookie, "/xsxk/xklc_view?jx0502zbid="+id, listPath, false)
	if err != nil {
		return "", err
	}
	doc, err := html.Parse(strings.NewReader(rules))
	if err != nil {
		return "", errors.New("批次设置解析失败")
	}
	text := strings.ReplaceAll(pageText(doc), " ", "")
	_, control, found := strings.Cut(text, "选课控制")
	control = strings.TrimLeft(control, "：:")
	if found && strings.HasPrefix(control, "只可退课") {
		return "", ErrNoRound
	}
	if !found || !(strings.HasPrefix(control, "只可选课") || strings.HasPrefix(control, "可选可退") || strings.HasPrefix(control, "可选课可退课")) {
		return "", errors.New("批次未确认允许选课，请核对选课控制")
	}
	return id, nil
}

func (c *Client) CheckCandidate(ctx context.Context, cookie, id, classID string) (int, error) {
	for _, check := range []string{"checkXq", "checkXscj"} {
		body, err := c.selectionGET(ctx, cookie, "/xsxkkc/"+check+"?jx0404id="+url.QueryEscape(classID), indexPath(id), true)
		if err != nil {
			return 0, err
		}
		var res struct {
			Status  json.Number `json:"status"`
			Success *bool       `json:"success"`
		}
		if json.Unmarshal([]byte(body), &res) != nil || (res.Success != nil && !*res.Success) {
			return 0, errors.New("教学班预检响应无效")
		}
		switch res.Status.String() {
		case "0":
		case "1":
			if check == "checkXq" {
				return 0, errors.New("跨校区选课需要本人确认")
			}
			return 0, errors.New("该课程成绩已经及格")
		case "2":
			if check == "checkXscj" {
				return 2, nil
			}
			fallthrough
		default:
			return 0, errors.New("未知的教学班预检状态")
		}
	}
	return 1, nil
}
