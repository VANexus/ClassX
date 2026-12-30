package curriculum

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"
	"socl-x/internal/jwxt"
	"socl-x/internal/realtime"
	"socl-x/internal/store"
)

const (
	TemplateTTL     = 90 * 24 * time.Hour
	ProgressTTL     = 7 * 24 * time.Hour
	RefreshCooldown = 10 * time.Minute
)

var ErrCooldownActive = errors.New("刷新冷却中")

type CooldownError struct {
	RetryAfterSeconds int
}

func (e CooldownError) Error() string {
	return fmt.Sprintf("操作过于频繁，请在 %d 秒后重试", e.RetryAfterSeconds)
}

func (e CooldownError) Unwrap() error { return ErrCooldownActive }

type PortalFetcher interface {
	FetchCurriculumPlan(ctx context.Context, cookie string) (*jwxt.ParsedCurriculumPlan, []byte, error)
	FetchAcademicProgress(ctx context.Context, cookie, overridePath string) (*jwxt.ParsedAcademicProgress, []byte, error)
}

type Service struct {
	store        Store
	bus          realtime.Bus
	portal       PortalFetcher
	overridePath string
	sf           singleflight.Group
}

func NewService(st Store, bus realtime.Bus, portal PortalFetcher, overridePath string) *Service {
	return &Service{
		store:        st,
		bus:          bus,
		portal:       portal,
		overridePath: overridePath,
	}
}

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func gzipBytes(raw []byte) []byte {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	_, _ = gw.Write(raw)
	_ = gw.Close()
	return buf.Bytes()
}

type sfFetchResult struct {
	tpl            *TemplateDoc
	bind           *UserBindingDoc
	latest         *ProgressSnapshotDoc
	degradedReason string
	sessionExpired bool
}

// GetDiagnosticWithCooldown builds a three-source academic diagnostic with a configurable refresh cooldown.
func (s *Service) GetDiagnostic(
	ctx context.Context,
	userID, studentNo, cookie, selectionTerm string,
	enrolled []jwxt.EnrolledCourse,
	catalog []store.Course,
	prefs *store.AcademicPrefs,
	allowFetch, forceRefresh bool,
	nowMs int64,
) (*Diagnostic, error) {
	return s.GetDiagnosticWithCooldown(ctx, userID, studentNo, cookie, selectionTerm, enrolled, catalog, prefs, allowFetch, forceRefresh, RefreshCooldown, nowMs)
}

// GetDiagnosticWithCooldown builds a three-source academic diagnostic using the provided cooldown duration.
func (s *Service) GetDiagnosticWithCooldown(
	ctx context.Context,
	userID, studentNo, cookie, selectionTerm string,
	enrolled []jwxt.EnrolledCourse,
	catalog []store.Course,
	prefs *store.AcademicPrefs,
	allowFetch, forceRefresh bool,
	cooldown time.Duration,
	nowMs int64,
) (*Diagnostic, error) {
	if s.store == nil {
		return nil, errors.New("培养方案缓存服务暂不可用")
	}
	if cooldown <= 0 {
		cooldown = RefreshCooldown
	}
	if forceRefresh && s.bus != nil {
		allowed, retryAfter, err := s.bus.TryAcquireCooldown(ctx, "plan:refresh:"+userID, cooldown)
		if err == nil && !allowed {
			secs := int(math.Ceil(retryAfter.Seconds()))
			if secs < 1 {
				secs = 1
			}
			return nil, CooldownError{RetryAfterSeconds: secs}
		}
	}

	val, err, _ := s.sf.Do(userID, func() (any, error) {
		res := sfFetchResult{}
		b, _ := s.store.GetBinding(ctx, userID)
		if b != nil {
			t, _ := s.store.GetTemplateByID(ctx, b.TemplateID)
			res.tpl = t
			res.bind = b
		}
		snap, _ := s.store.GetLatestSnapshot(ctx, userID)
		res.latest = snap

		needTpl := allowFetch && cookie != "" && (forceRefresh || res.tpl == nil || res.bind == nil || res.bind.ExpiresAt <= nowMs)
		needProg := allowFetch && cookie != "" && (forceRefresh || res.latest == nil || res.latest.FetchedAt+ProgressTTL.Milliseconds() <= nowMs)

		if needTpl && s.portal != nil {
			plan, rawHTML, err := s.portal.FetchCurriculumPlan(ctx, cookie)
			if err != nil {
				if errors.Is(err, jwxt.ErrSession) {
					res.sessionExpired = true
				}
				res.degradedReason = appendReason(res.degradedReason, "培养方案抓取失败："+err.Error())
			} else {
				h := sha256Hex(append([]byte(plan.PlanTitle+"\x00"), rawHTML...))
				existing, _ := s.store.GetTemplateByHash(ctx, h)
				if existing == nil {
					existing = &TemplateDoc{
						TemplateID:    uuid.NewString(),
						PlanTitle:     plan.PlanTitle,
						ContentSHA256: h,
						ParsedPlan:    plan,
						RawHTMLGzip:   gzipBytes(rawHTML),
						UpdatedAt:     nowMs,
					}
					_ = s.store.UpsertTemplate(ctx, *existing)
				}
				nb := UserBindingDoc{
					UserID:        userID,
					TemplateID:    existing.TemplateID,
					PlanTitle:     existing.PlanTitle,
					ContentSHA256: h,
					FetchedAt:     nowMs,
					ExpiresAt:     nowMs + TemplateTTL.Milliseconds(),
				}
				_ = s.store.UpsertBinding(ctx, nb)
				res.tpl = existing
				res.bind = &nb
			}
		}

		if needProg && s.portal != nil {
			prog, rawProg, err := s.portal.FetchAcademicProgress(ctx, cookie, s.overridePath)
			if err != nil {
				if errors.Is(err, jwxt.ErrSession) {
					res.sessionExpired = true
				}
				res.degradedReason = appendReason(res.degradedReason, "学业进度接口不可用，已降级为方案+当前课表诊断")
				if res.latest == nil {
					fallback := ProgressSnapshotDoc{
						SnapshotID:    uuid.NewString(),
						UserID:        userID,
						SelectionTerm: selectionTerm,
						ContentSHA256: "fallback:" + selectionTerm,
						Source:        SourceFallbackTimetable,
						FetchedAt:     nowMs,
						LastCheckedAt: nowMs,
					}
					_ = s.store.InsertSnapshot(ctx, fallback)
					res.latest = &fallback
				}
			} else {
				h := sha256Hex(rawProg)
				if res.latest != nil && res.latest.ContentSHA256 == h && res.latest.Source == SourceThreeWay {
					_ = s.store.TouchSnapshotChecked(ctx, res.latest.SnapshotID, nowMs)
					res.latest.LastCheckedAt = nowMs
				} else {
					ns := ProgressSnapshotDoc{
						SnapshotID:     uuid.NewString(),
						UserID:         userID,
						SelectionTerm:  selectionTerm,
						ContentSHA256:  h,
						Source:         SourceThreeWay,
						ParsedProgress: prog,
						EarnedTotal:    prog.EarnedTotal,
						FetchedAt:      nowMs,
						LastCheckedAt:  nowMs,
					}
					_ = s.store.InsertSnapshot(ctx, ns)
					res.latest = &ns
				}
			}
		}
		return res, nil
	})
	if err != nil {
		return nil, err
	}
	res := val.(sfFetchResult)
	if forceRefresh && res.sessionExpired && s.bus != nil {
		_ = s.bus.ReleaseCooldown(ctx, "plan:refresh:"+userID)
	}

	snaps, _ := s.store.ListSnapshots(ctx, userID, 12)
	return buildDiagnostic(studentNo, selectionTerm, res.tpl, res.bind, res.latest, snaps, enrolled, catalog, prefs, res.degradedReason), nil
}

type AdminTemplateSummary struct {
	TemplateID   string `json:"templateId"`
	PlanTitle    string `json:"planTitle"`
	College      string `json:"college"`
	HashPrefix   string `json:"hashPrefix"`
	CourseCount  int    `json:"courseCount"`
	BindingCount int    `json:"bindingCount"`
	UpdatedAt    int64  `json:"updatedAt"`
	EarliestExp  int64  `json:"earliestExpiresAt"`
}

type AdminCurriculumStats struct {
	TemplateCount        int     `json:"templateCount"`
	BindingCount         int     `json:"bindingCount"`
	SnapshotCount        int     `json:"snapshotCount"`
	FallbackBindingCount int     `json:"fallbackBindingCount"`
	FallbackRatePct      float64 `json:"fallbackRatePct"`
}

type AdminCurriculumOverview struct {
	Stats     AdminCurriculumStats   `json:"stats"`
	Templates []AdminTemplateSummary `json:"templates"`
}

type UserBindingSummary struct {
	HasBinding bool   `json:"hasBinding"`
	TemplateID string `json:"templateId,omitempty"`
	PlanTitle  string `json:"planTitle,omitempty"`
	FetchedAt  int64  `json:"fetchedAt,omitempty"`
	ExpiresAt  int64  `json:"expiresAt,omitempty"`
}

func (s *Service) AdminOverview(ctx context.Context) (*AdminCurriculumOverview, error) {
	if s.store == nil {
		return nil, errors.New("培养方案缓存服务暂不可用")
	}
	templates, err := s.store.ListAllTemplates(ctx)
	if err != nil {
		return nil, err
	}
	bindings, err := s.store.ListAllBindings(ctx)
	if err != nil {
		return nil, err
	}
	snapCount, _ := s.store.CountSnapshotsTotal(ctx)

	counts := make(map[string]int, len(templates))
	earliest := make(map[string]int64, len(templates))
	fallback := 0
	for _, b := range bindings {
		counts[b.TemplateID]++
		if b.ExpiresAt > 0 {
			if cur, ok := earliest[b.TemplateID]; !ok || b.ExpiresAt < cur {
				earliest[b.TemplateID] = b.ExpiresAt
			}
		}
		if latest, e := s.store.GetLatestSnapshot(ctx, b.UserID); e == nil && (latest == nil || latest.Source == SourceFallbackTimetable) {
			fallback++
		}
	}
	rate := 0.0
	if len(bindings) > 0 {
		rate = math.Round(float64(fallback)*1000/float64(len(bindings))) / 10
	}
	items := make([]AdminTemplateSummary, 0, len(templates))
	for _, t := range templates {
		hashPrefix := t.ContentSHA256
		if len(hashPrefix) > 12 {
			hashPrefix = hashPrefix[:12]
		}
		college := ""
		courseCount := 0
		if t.ParsedPlan != nil {
			college = t.ParsedPlan.College
			courseCount = len(t.ParsedPlan.Courses)
		}
		items = append(items, AdminTemplateSummary{
			TemplateID:   t.TemplateID,
			PlanTitle:    t.PlanTitle,
			College:      college,
			HashPrefix:   hashPrefix,
			CourseCount:  courseCount,
			BindingCount: counts[t.TemplateID],
			UpdatedAt:    t.UpdatedAt,
			EarliestExp:  earliest[t.TemplateID],
		})
	}
	return &AdminCurriculumOverview{
		Stats: AdminCurriculumStats{
			TemplateCount:        len(templates),
			BindingCount:         len(bindings),
			SnapshotCount:        snapCount,
			FallbackBindingCount: fallback,
			FallbackRatePct:      rate,
		},
		Templates: items,
	}, nil
}

func (s *Service) AdminInvalidateTemplate(ctx context.Context, templateID string) (int, error) {
	if s.store == nil {
		return 0, errors.New("培养方案缓存服务暂不可用")
	}
	return s.store.DeleteTemplateByID(ctx, templateID)
}

func (s *Service) AdminClearUserCooldown(ctx context.Context, userID string) error {
	if s.bus == nil {
		return nil
	}
	return s.bus.ReleaseCooldown(ctx, "plan:refresh:"+userID)
}

func (s *Service) GetUserBindingSummary(ctx context.Context, userID string) UserBindingSummary {
	if s.store == nil {
		return UserBindingSummary{}
	}
	b, err := s.store.GetBinding(ctx, userID)
	if err != nil || b == nil {
		return UserBindingSummary{}
	}
	return UserBindingSummary{
		HasBinding: true,
		TemplateID: b.TemplateID,
		PlanTitle:  b.PlanTitle,
		FetchedAt:  b.FetchedAt,
		ExpiresAt:  b.ExpiresAt,
	}
}

func appendReason(cur, add string) string {
	if cur == "" {
		return add
	}
	return cur + "；" + add
}

// InferSemester derives the current semester number (1-8) from GDUFE student ID prefix + term string.
// E.g. studentNo "25251004148" (2025 cohort) + term "2026-2027-2" => semester 4.
func InferSemester(studentNo, selectionTerm string) int {
	if len(studentNo) < 2 {
		return 0
	}
	cohort2, err := strconv.Atoi(studentNo[:2])
	if err != nil || cohort2 < 10 || cohort2 > 50 {
		return 0
	}
	cohortYear := 2000 + cohort2
	parts := strings.Split(selectionTerm, "-")
	if len(parts) < 3 {
		return 0
	}
	startYear, err1 := strconv.Atoi(parts[0])
	termIdx, err2 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || (termIdx != 1 && termIdx != 2) {
		return 0
	}
	sem := (startYear-cohortYear)*2 + termIdx
	if sem < 1 {
		return 1
	}
	if sem > 8 {
		return 8
	}
	return sem
}

func InferCampus(enrolled []jwxt.EnrolledCourse, catalog []store.Course) string {
	if len(enrolled) == 0 || len(catalog) == 0 {
		return ""
	}
	byID := make(map[string]string, len(catalog))
	for _, c := range catalog {
		if c.ClassID != "" && c.Campus != "" {
			byID[c.ClassID] = c.Campus
		}
	}
	counts := map[string]int{}
	for _, e := range enrolled {
		if cp := byID[e.ClassID]; cp != "" {
			counts[cp]++
		}
	}
	best, bestN := "", 0
	for cp, n := range counts {
		if n > bestN {
			best, bestN = cp, n
		}
	}
	return best
}

func buildDiagnostic(
	studentNo, selectionTerm string,
	tpl *TemplateDoc,
	bind *UserBindingDoc,
	latest *ProgressSnapshotDoc,
	snaps []ProgressSnapshotDoc,
	enrolled []jwxt.EnrolledCourse,
	catalog []store.Course,
	prefs *store.AcademicPrefs,
	degradedReason string,
) *Diagnostic {
	inferredSem := InferSemester(studentNo, selectionTerm)
	activeSem := inferredSem
	inferredCampus := InferCampus(enrolled, catalog)
	activeCampus := inferredCampus
	if prefs != nil {
		if prefs.CurrentSemester >= 1 && prefs.CurrentSemester <= 8 {
			activeSem = prefs.CurrentSemester
		}
		if prefs.Campus != "" {
			activeCampus = prefs.Campus
		}
	}

	diag := &Diagnostic{
		HasPlan:          tpl != nil && tpl.ParsedPlan != nil,
		SelectionTerm:    selectionTerm,
		InferredSemester: inferredSem,
		ActiveSemester:   activeSem,
		InferredCampus:   inferredCampus,
		ActiveCampus:     activeCampus,
		Snapshots:        buildSnapshotSummaries(snaps),
		Cache: CacheMeta{
			DegradedReason: degradedReason,
		},
	}
	if bind != nil {
		diag.Cache.TemplateFetchedAt = bind.FetchedAt
		diag.Cache.TemplateExpiresAt = bind.ExpiresAt
	}
	if latest != nil {
		diag.Cache.ProgressFetchedAt = latest.FetchedAt
		diag.Cache.ProgressCheckedAt = latest.LastCheckedAt
		diag.Cache.ProgressSource = latest.Source
	}

	enrolledCodes := map[string]bool{}
	enrolledNames := map[string]bool{}
	inProgressCredits := 0.0
	for _, e := range enrolled {
		if e.CourseCode != "" {
			enrolledCodes[e.CourseCode] = true
		}
		if e.CourseName != "" {
			enrolledNames[strings.TrimSpace(e.CourseName)] = true
		}
		inProgressCredits += e.CreditsNum
	}
	diag.TotalInProgress = round1(inProgressCredits)

	if !diag.HasPlan {
		return diag
	}

	plan := tpl.ParsedPlan
	diag.PlanTitle = plan.PlanTitle
	diag.College = plan.College
	diag.TotalRequired = plan.TotalRequired

	passedByCode := map[string]float64{}
	passedByName := map[string]float64{}
	if latest != nil && latest.ParsedProgress != nil {
		diag.TotalEarned = latest.ParsedProgress.EarnedTotal
		passedByCode = latest.ParsedProgress.PassedByCode
		passedByName = latest.ParsedProgress.PassedByName
	}

	// Module map from catalog for enrolled courses.
	catModuleByCode := map[string]string{}
	catModuleByName := map[string]string{}
	for _, c := range catalog {
		if c.CourseCode != "" && c.Module != "" {
			catModuleByCode[c.CourseCode] = c.Module
		}
		if c.CourseName != "" && c.Module != "" {
			catModuleByName[strings.TrimSpace(c.CourseName)] = c.Module
		}
	}

	// Aggregate category earned/inProgress.
	modKeys := []struct {
		key, label string
		match      func(category, nature string) bool
	}{
		{"通识必修课", "通识必修（含体育）", func(cat, nat string) bool { return strings.Contains(cat, "通识") && nat == "必修" }},
		{"通识选修课", "通识选修", func(cat, nat string) bool { return strings.Contains(cat, "通识") && nat == "选修" }},
		{"学科基础课", "学科基础", func(cat, _ string) bool { return strings.Contains(cat, "学科基础") }},
		{"专业必修课", "专业必修", func(cat, nat string) bool { return strings.Contains(cat, "专业") && nat == "必修" }},
		{"专业选修课", "专业选修", func(cat, nat string) bool { return strings.Contains(cat, "专业") && nat == "选修" }},
	}

	earnedByKey := map[string]float64{}
	inProgByKey := map[string]float64{}

	for _, pc := range plan.Courses {
		earned := passedByCode[pc.CourseCode]
		if earned == 0 {
			earned = passedByName[strings.TrimSpace(pc.CourseName)]
		}
		isEnrolled := enrolledCodes[pc.CourseCode] || enrolledNames[strings.TrimSpace(pc.CourseName)]
		status := StatusUpcoming
		switch {
		case earned > 0:
			status = StatusCompleted
		case isEnrolled:
			status = StatusEnrolledNow
		case activeSem > 0 && hasEarlierSem(pc.SuggestedSemesters, activeSem):
			status = StatusOverdue
		case activeSem > 0 && containsInt(pc.SuggestedSemesters, activeSem):
			status = StatusCurrentTermDue
		}
		diag.Courses = append(diag.Courses, DiagnosedCourse{
			Category:           pc.Category,
			Nature:             pc.Nature,
			Module:             pc.Module,
			CourseCode:         pc.CourseCode,
			CourseName:         pc.CourseName,
			Credits:            pc.Credits,
			SuggestedSemesters: pc.SuggestedSemesters,
			Status:             status,
			EarnedCredits:      earned,
			MinorApplicable:    pc.MinorApplicable,
			ExamMode:           pc.ExamMode,
		})
		for _, mk := range modKeys {
			if mk.match(pc.Category, pc.Nature) {
				if earned > 0 {
					earnedByKey[mk.key] += earned
				} else if isEnrolled {
					inProgByKey[mk.key] += pc.Credits
				}
				break
			}
		}
	}

	// Augment module earned credits directly from xyjdcx sections (captures electives not listed in pyfazd table).
	if latest != nil && latest.ParsedProgress != nil {
		for _, sec := range latest.ParsedProgress.Sections {
			switch {
			case strings.Contains(sec.Title, "体育") || strings.Contains(sec.Title, "通识课必修"):
				earnedByKey["通识必修课"] = math.Max(earnedByKey["通识必修课"], sec.EarnedCredits)
			case strings.Contains(sec.Title, "通识课选修"):
				earnedByKey["通识选修课"] = sec.EarnedCredits
			case strings.Contains(sec.Title, "学科基础"):
				earnedByKey["学科基础课"] = math.Max(earnedByKey["学科基础课"], sec.EarnedCredits)
			case strings.Contains(sec.Title, "专业课必修"):
				earnedByKey["专业必修课"] = math.Max(earnedByKey["专业必修课"], sec.EarnedCredits)
			case strings.Contains(sec.Title, "专业课选修"):
				earnedByKey["专业选修课"] = math.Max(earnedByKey["专业选修课"], sec.EarnedCredits)
			}
		}
	}

	for _, mk := range modKeys {
		req := plan.CategoryTargets[mk.key]
		if req <= 0 {
			continue
		}
		e := round1(earnedByKey[mk.key])
		ip := round1(inProgByKey[mk.key])
		gap := round1(math.Max(0, req-e-ip))
		diag.ModuleGaps = append(diag.ModuleGaps, ModuleGap{
			Key:        mk.key,
			Label:      mk.label,
			Required:   req,
			Earned:     e,
			InProgress: ip,
			Gap:        gap,
		})
	}

	// Sub-module hard constraints (e.g. 通识选修「文学与艺术 ≥2」).
	for _, rule := range plan.SubModuleRules {
		earned := 0.0
		inProg := 0.0
		if latest != nil && latest.ParsedProgress != nil {
			for _, sec := range latest.ParsedProgress.Sections {
				for _, c := range sec.Courses {
					if c.Passed && strings.Contains(c.Module, rule.Module) {
						earned += c.EarnedCredits
					}
				}
			}
		}
		for _, e := range enrolled {
			mod := catModuleByCode[e.CourseCode]
			if mod == "" {
				mod = catModuleByName[strings.TrimSpace(e.CourseName)]
			}
			if strings.Contains(mod, rule.Module) {
				inProg += e.CreditsNum
			}
		}
		gap := round1(math.Max(0, rule.MinCredits-earned-inProg))
		diag.SubModuleGaps = append(diag.SubModuleGaps, SubModuleGap{
			ParentCategory: rule.ParentCategory,
			Module:         rule.Module,
			MinCredits:     rule.MinCredits,
			Earned:         round1(earned),
			InProgress:     round1(inProg),
			Gap:            gap,
			Satisfied:      gap <= 0,
		})
	}

	diag.TotalGap = round1(math.Max(0, diag.TotalRequired-diag.TotalEarned-diag.TotalInProgress))
	return diag
}

func buildSnapshotSummaries(snaps []ProgressSnapshotDoc) []SnapshotSummary {
	out := make([]SnapshotSummary, 0, len(snaps))
	for i, s := range snaps {
		delta := 0.0
		if i+1 < len(snaps) && s.Source == SourceThreeWay && snaps[i+1].Source == SourceThreeWay {
			delta = round1(s.EarnedTotal - snaps[i+1].EarnedTotal)
		}
		out = append(out, SnapshotSummary{
			SnapshotID:    s.SnapshotID,
			SelectionTerm: s.SelectionTerm,
			Source:        s.Source,
			EarnedTotal:   s.EarnedTotal,
			DeltaFromPrev: delta,
			FetchedAt:     s.FetchedAt,
			LastCheckedAt: s.LastCheckedAt,
		})
	}
	return out
}

func hasEarlierSem(sems []int, activeSem int) bool {
	if len(sems) == 0 {
		return false
	}
	maxSem := sems[0]
	for _, s := range sems[1:] {
		if s > maxSem {
			maxSem = s
		}
	}
	return maxSem < activeSem
}

func containsInt(slice []int, v int) bool {
	for _, x := range slice {
		if x == v {
			return true
		}
	}
	return false
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

// TagCourse returns a concise curriculum relevance signal for one catalog offering.
func TagCourse(c store.Course, diag *Diagnostic) CoursePlanTag {
	if diag == nil || !diag.HasPlan {
		return CoursePlanTag{Kind: TagNone}
	}
	for _, dc := range diag.Courses {
		if (c.CourseCode != "" && dc.CourseCode == c.CourseCode) || strings.TrimSpace(dc.CourseName) == strings.TrimSpace(c.CourseName) {
			switch dc.Status {
			case StatusCompleted:
				return CoursePlanTag{Kind: TagCompleted, Label: "方案已修", Priority: -10, Module: dc.Module}
			case StatusEnrolledNow:
				return CoursePlanTag{Kind: TagAlreadyEnrolled, Label: "本学期已选", Priority: -10, Module: dc.Module}
			case StatusOverdue:
				return CoursePlanTag{Kind: TagOverdue, Label: "历史欠账", Priority: 100, Module: dc.Module}
			case StatusCurrentTermDue:
				return CoursePlanTag{Kind: TagCurrentTerm, Label: "本学期应修", Priority: 80, Module: dc.Module}
			}
		}
	}
	for _, rule := range diag.SubModuleGaps {
		if !rule.Satisfied && c.Module != "" && strings.Contains(c.Module, rule.Module) {
			return CoursePlanTag{Kind: TagSubModuleReq, Label: rule.Module + "硬约束", Priority: 90, Module: rule.Module}
		}
	}
	for _, mg := range diag.ModuleGaps {
		if mg.Gap <= 0 {
			continue
		}
		if mg.Key == "通识选修课" && strings.Contains(c.Category, "通识") {
			return CoursePlanTag{Kind: TagModuleGap, Label: "通识选修缺口", Priority: 50, Module: c.Module}
		}
		if mg.Key == "专业选修课" && strings.Contains(c.Category, "专业选修") {
			return CoursePlanTag{Kind: TagModuleGap, Label: "专业选修缺口", Priority: 55, Module: c.Module}
		}
		if (mg.Key == "学科基础课" || mg.Key == "专业必修课") && strings.Contains(c.Category, "必修") {
			return CoursePlanTag{Kind: TagModuleGap, Label: "必修模块缺口", Priority: 60, Module: c.Module}
		}
	}
	return CoursePlanTag{Kind: TagNone}
}
