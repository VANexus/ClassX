package reputation

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	parenRemarkRe = regexp.MustCompile(`[（(][^）)]*[）)]`)
	teacherSplitRe = regexp.MustCompile(`[,，、;/\s]+`)
	spaceRe       = regexp.MustCompile(`\s+`)
	reviewCountRe = regexp.MustCompile(`(\d+)\s*(?:人评课|有效评|条评|评(?:[^分]|$))`)
	postCountRe   = regexp.MustCompile(`(\d+)\s*帖`)
	scoreParenRe  = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*[-~～]\s*(\d+(?:\.\d+)?)\s*分`)
)

var romanReplacer = strings.NewReplacer(
	"（", "(",
	"）", ")",
	"Ⅴ", "V",
	"Ⅳ", "IV",
	"Ⅲ", "III",
	"Ⅱ", "II",
	"Ⅰ", "I",
	"＋", "+",
)

var teacherPlaceholders = map[string]bool{
	"":        true,
	"—":       true,
	"-":       true,
	"--":      true,
	"未知":      true,
	"待定":      true,
	"无":       true,
	"课表未列教师":  true,
	"未注明":     true,
}

func resolveAlias(key string, aliases map[string]string) string {
	seen := make(map[string]bool, 4)
	cur := key
	for len(aliases) > 0 {
		if seen[cur] {
			break
		}
		seen[cur] = true
		next, ok := aliases[cur]
		if !ok || next == "" {
			break
		}
		cur = next
	}
	return cur
}

func normalizeCourseRaw(raw string) string {
	s := strings.TrimSpace(raw)
	s = romanReplacer.Replace(s)
	s = spaceRe.ReplaceAllString(s, "")
	return strings.ToLower(s)
}

func NormalizeCourseName(raw string, aliases map[string]string) string {
	base := normalizeCourseRaw(raw)
	if base == "" {
		return ""
	}
	return normalizeCourseRaw(resolveAlias(base, aliases))
}

func normalizeTeacherToken(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, ",，、;；.")
	return strings.ToLower(strings.TrimSpace(s))
}

func NormalizeTeachers(raw string, aliases map[string]string) []string {
	cleaned := parenRemarkRe.ReplaceAllString(raw, " ")
	parts := teacherSplitRe.Split(cleaned, -1)
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		tok := strings.TrimSpace(strings.Trim(p, ",，、;；."))
		if teacherPlaceholders[tok] {
			continue
		}
		norm := normalizeTeacherToken(tok)
		if teacherPlaceholders[norm] {
			continue
		}
		if len(aliases) > 0 {
			mapped := resolveAlias(norm, aliases)
			if mapped != "" {
				norm = normalizeTeacherToken(mapped)
			}
		}
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, norm)
	}
	return out
}

func ComputeTier(score *float64) string {
	if score == nil {
		return TierUnrated
	}
	if *score >= 4.0 {
		return TierRed
	}
	if *score <= 2.5 {
		return TierBlack
	}
	return TierNeutral
}

func ExtractTagsAndSample(statsText, attendance, exam, grading string) (sampleCount int, lowSample bool, attTag, examTag, gradeTag string) {
	for _, m := range reviewCountRe.FindAllStringSubmatch(statsText, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n > sampleCount {
			sampleCount = n
		}
	}
	posts := 0
	for _, m := range postCountRe.FindAllStringSubmatch(statsText, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n > posts {
			posts = n
		}
	}
	if strings.Contains(statsText, "低样本") || strings.Contains(statsText, "信息少") || (sampleCount == 1 && posts <= 1) {
		lowSample = true
	}

	attTag = classifyAttendance(attendance)
	examTag = classifyExam(exam)
	gradeTag = classifyGrading(grading)
	return sampleCount, lowSample, attTag, examTag, gradeTag
}

func classifyAttendance(s string) string {
	switch {
	case s == "" || s == "未注明":
		return ""
	case strings.Contains(s, "不点名") || strings.Contains(s, "几乎不") || strings.Contains(s, "从不"):
		return "少点名"
	case strings.Contains(s, "总是") || strings.Contains(s, "每节") || strings.Contains(s, "严格"):
		return "常点名"
	case strings.Contains(s, "偶尔") || strings.Contains(s, "偶有") || strings.Contains(s, "有时"):
		return "偶点名"
	default:
		return "有考勤"
	}
}

func classifyExam(s string) string {
	switch {
	case s == "" || s == "未注明":
		return ""
	case strings.Contains(s, "开卷"):
		return "开卷"
	case strings.Contains(s, "闭卷"):
		return "闭卷"
	case strings.Contains(s, "论文") || strings.Contains(s, "作文") || strings.Contains(s, "报告"):
		return "论文/报告"
	case strings.Contains(s, "PPT") || strings.Contains(s, "ppt") || strings.Contains(s, "展示"):
		return "展示/PPT"
	case strings.Contains(s, "其他"):
		return "其他考核"
	default:
		return "考核详见"
	}
}

func classifyGrading(s string) string {
	switch {
	case s == "" || s == "未注明":
		return ""
	case strings.Contains(s, "90分以上") || strings.Contains(s, "100") || strings.Contains(s, "95") || strings.Contains(s, "96") || strings.Contains(s, "98") || strings.Contains(s, "99") || strings.Contains(s, "给分高") || strings.Contains(s, "平时分高"):
		return "给分友好"
	case strings.Contains(s, "60-70") || strings.Contains(s, "控分") || strings.Contains(s, "给分低") || strings.Contains(s, "杀手") || strings.Contains(s, "挂科"):
		return "给分偏严"
	case strings.Contains(s, "80-90"):
		return "80-90分"
	case strings.Contains(s, "70-80"):
		return "70-80分"
	case scoreParenRe.MatchString(s):
		m := scoreParenRe.FindStringSubmatch(s)
		return m[1] + "-" + m[2] + "分"
	default:
		return ""
	}
}
