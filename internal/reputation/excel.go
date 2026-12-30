package reputation

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// ParseExcelBytes parses an uploaded .xlsx purely in memory (zero temp files).
func ParseExcelBytes(raw []byte) ([]EntryPayload, []string, error) {
	if len(raw) == 0 {
		return nil, nil, errors.New("上传文件为空")
	}
	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, fmt.Errorf("无法读取 Excel 文件: %w", err)
	}
	defer func() { _ = f.Close() }()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, nil, errors.New("Excel 中没有工作表")
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return nil, nil, fmt.Errorf("读取工作表失败: %w", err)
	}

	headerIdx := -1
	cols := map[string]int{}
	limit := min(len(rows), 10)
	for i := 0; i < limit; i++ {
		found := map[string]int{}
		for j, cell := range rows[i] {
			h := strings.TrimSpace(cell)
			if h != "" {
				found[h] = j
			}
		}
		if hasAnyHeader(found, "课程", "课程名称") && hasAnyHeader(found, "老师", "教师", "上课教师") {
			headerIdx = i
			cols = found
			break
		}
	}
	if headerIdx < 0 {
		return nil, nil, errors.New("未找到包含「课程」与「老师」的表头行")
	}

	get := func(row []string, names ...string) string {
		for _, n := range names {
			if idx, ok := cols[n]; ok && idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
		}
		return ""
	}
	getContains := func(row []string, kw string) string {
		for h, idx := range cols {
			if strings.Contains(h, kw) && idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
		}
		return ""
	}

	var entries []EntryPayload
	var warnings []string
	for i := headerIdx + 1; i < len(rows); i++ {
		row := rows[i]
		course := get(row, "课程", "课程名称")
		teacher := get(row, "老师", "教师", "上课教师")
		if course == "" && teacher == "" {
			continue
		}
		if course == "" {
			warnings = append(warnings, fmt.Sprintf("第 %d 行缺少课程名，已跳过", i+1))
			continue
		}
		scoreStr := get(row, "推荐指数", "综合评分", "评分")
		score := parseOptionalScore(scoreStr)
		reasons := get(row, "原因（好评/差评）", "原因", "评语")
		if reasons == "" {
			reasons = getContains(row, "原因")
		}
		stats := get(row, "总体评价及评价数量", "评价数量", "统计")
		if stats == "" {
			stats = getContains(row, "总体评价")
		}
		entries = append(entries, EntryPayload{
			Board:        get(row, "板块", "类别", "模块"),
			CourseName:   course,
			TeacherName:  teacher,
			Score:        score,
			StatsSummary: stats,
			Campus:       get(row, "校区"),
			Reasons:      reasons,
			Attendance:   get(row, "考勤点名情况", "考勤", "点名"),
			ExamMode:     get(row, "考试方式", "考核方式", "考核"),
			Grading:      get(row, "平时分情况", "平时分", "给分"),
			SourceTag:    "xlsx_import",
		})
	}
	if len(entries) == 0 {
		return nil, warnings, errors.New("未解析到任何有效口碑记录")
	}
	return entries, warnings, nil
}

func hasAnyHeader(m map[string]int, names ...string) bool {
	for _, n := range names {
		if _, ok := m[n]; ok {
			return true
		}
	}
	return false
}

func parseOptionalScore(raw string) *float64 {
	s := strings.TrimSpace(raw)
	if s == "" || s == "—" || s == "-" || s == "暂无" || s == "N/A" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 || v > 5 {
		return nil
	}
	return &v
}
