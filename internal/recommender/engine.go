package recommender

import (
	"math"
	"sort"
	"strings"

	"socl-x/internal/curriculum"
	"socl-x/internal/jwxt"
	"socl-x/internal/reputation"
	"socl-x/internal/schedule"
	"socl-x/internal/store"
)

const (
	StrategyGapFirst         = "gap_first"
	StrategyReputationFirst  = "reputation_first"
	StrategyCompactNoMorning = "compact_no_morning"
)

type Request struct {
	TargetCredits       float64  `json:"targetCredits"`
	Campus              string   `json:"campus"`
	NoEarlyMorning      bool     `json:"noEarlyMorning"`
	AvoidBlack          bool     `json:"avoidBlack"`
	PreferCompact       bool     `json:"preferCompact"`
	IncludeFullForWatch bool     `json:"includeFullForWatch"`
	LockedClassIDs      []string `json:"lockedClassIds,omitempty"`
	ExcludedClassIDs    []string `json:"excludedClassIds,omitempty"`
}

type RecommendedItem struct {
	ClassID      string                `json:"classId"`
	Endpoint     string                `json:"endpoint"`
	CourseCode   string                `json:"courseCode"`
	CourseName   string                `json:"courseName"`
	Teacher      string                `json:"teacher"`
	ScheduleRaw  string                `json:"scheduleRaw"`
	Room         string                `json:"room"`
	Campus       string                `json:"campus"`
	CreditsNum   float64               `json:"creditsNum"`
	Module       string                `json:"module"`
	Seats        int                   `json:"seats"`
	Capacity     int                   `json:"capacity"`
	Reason       string                `json:"reason"`
	PlanTag      curriculum.CoursePlanTag `json:"planTag"`
	Reputation   *reputation.MatchBadge `json:"reputation,omitempty"`
	Backups      []BackupOption        `json:"backups,omitempty"`
}

type BackupOption struct {
	ClassID     string  `json:"classId"`
	Endpoint    string  `json:"endpoint"`
	Teacher     string  `json:"teacher"`
	ScheduleRaw string  `json:"scheduleRaw"`
	Seats       int     `json:"seats"`
	Score       *float64 `json:"score,omitempty"`
	Tier        string  `json:"tier,omitempty"`
}

type Plan struct {
	Strategy     string            `json:"strategy"`
	Title        string            `json:"title"`
	Description  string            `json:"description"`
	TotalCredits float64           `json:"totalCredits"`
	AvgScore     float64           `json:"avgScore"`
	EarlyCount   int               `json:"earlyCount"`
	GapCovered   int               `json:"gapCovered"`
	Items        []RecommendedItem `json:"items"`
}

type cand struct {
	course      store.Course
	slots       []schedule.Slot
	isEarly     bool
	dayMask     uint8
	planTag     curriculum.CoursePlanTag
	rep         reputation.MatchBadge
	hasRep      bool
	smoothScore float64
}

func Generate(
	req Request,
	catalog []store.Course,
	enrolled []jwxt.EnrolledCourse,
	diag *curriculum.Diagnostic,
	repSvc *reputation.Service,
) []Plan {
	if req.TargetCredits <= 0 {
		req.TargetCredits = 6
	}
	if req.TargetCredits > 18 {
		req.TargetCredits = 18
	}

	excluded := make(map[string]bool, len(req.ExcludedClassIDs))
	for _, id := range req.ExcludedClassIDs {
		excluded[id] = true
	}
	locked := make(map[string]bool, len(req.LockedClassIDs))
	for _, id := range req.LockedClassIDs {
		locked[id] = true
	}

	enrolledSlots := make([]schedule.Slot, 0, len(enrolled)*2)
	enrolledCodes := map[string]bool{}
	var enrolledDayMask uint8
	for _, e := range enrolled {
		slots := schedule.ParseSlots(e.ScheduleRaw)
		enrolledSlots = append(enrolledSlots, slots...)
		for _, s := range slots {
			if s.DayOfWeek >= 1 && s.DayOfWeek <= 7 {
				enrolledDayMask |= 1 << uint(s.DayOfWeek-1)
			}
		}
		if e.CourseCode != "" {
			enrolledCodes[e.CourseCode] = true
		}
	}

	// Build valid candidates + group backups by course key.
	cands := make([]cand, 0, len(catalog))
	byCourseKey := map[string][]cand{}
	for _, c := range catalog {
		if excluded[c.ClassID] {
			continue
		}
		if c.CreditsNum <= 0 {
			c.CreditsNum = 2
		}
		isLocked := locked[c.ClassID]
		if !isLocked {
			if c.CourseCode != "" && enrolledCodes[c.CourseCode] {
				continue
			}
			if !req.IncludeFullForWatch && c.Seats <= 0 {
				continue
			}
			if req.Campus != "" && c.Campus != "" && !strings.Contains(c.Campus, req.Campus) && !strings.Contains(req.Campus, c.Campus) {
				continue
			}
		}
		pt := curriculum.TagCourse(c, diag)
		if !isLocked && (pt.Kind == curriculum.TagCompleted || pt.Kind == curriculum.TagAlreadyEnrolled) {
			continue
		}
		slots := schedule.ParseSlots(c.ScheduleRaw)
		if !isLocked && conflictsAny(slots, enrolledSlots) {
			continue
		}
		early := hasEarlyMorning(slots)
		if !isLocked && req.NoEarlyMorning && early {
			continue
		}
		var badge reputation.MatchBadge
		hasRep := false
		if repSvc != nil && !repSvc.Degraded() {
			badge = repSvc.MatchCourse(c.CourseName, c.Teacher)
			if badge.MatchLevel != reputation.MatchNone || badge.TeacherBlackWarning {
				hasRep = true
			}
		}
		if !isLocked && req.AvoidBlack && hasRep && (badge.Tier == reputation.TierBlack || badge.TeacherBlackWarning) {
			continue
		}
		var dm uint8
		for _, s := range slots {
			if s.DayOfWeek >= 1 && s.DayOfWeek <= 7 {
				dm |= 1 << uint(s.DayOfWeek-1)
			}
		}
		item := cand{
			course:      c,
			slots:       slots,
			isEarly:     early,
			dayMask:     dm,
			planTag:     pt,
			rep:         badge,
			hasRep:      hasRep,
			smoothScore: bayesianScore(badge),
		}
		cands = append(cands, item)
		ck := courseGroupKey(c)
		byCourseKey[ck] = append(byCourseKey[ck], item)
	}

	strategies := []struct {
		id, title, desc string
	}{
		{StrategyGapFirst, "稳妥补缺", "优先补齐历史欠账、本学期应修与通识硬约束，兼顾余量安全度。"},
		{StrategyReputationFirst, "红榜优选", "优先选择高口碑红榜教师（低样本已平滑处理），同时覆盖缺口。"},
		{StrategyCompactNoMorning, "紧凑无早八", "最小化新增上课天数、尽量避开 1–2 节并保持课表紧凑。"},
	}

	var plans []Plan
	seenSig := map[string]bool{}
	for _, st := range strategies {
		chosen := beamSearch(st.id, req.TargetCredits, cands, locked, enrolledDayMask)
		if len(chosen) == 0 {
			continue
		}
		sig := planSignature(chosen)
		if seenSig[sig] && len(plans) > 0 {
			continue
		}
		seenSig[sig] = true
		plans = append(plans, buildPlan(st.id, st.title, st.desc, chosen, byCourseKey))
	}
	return plans
}

func courseGroupKey(c store.Course) string {
	if c.CourseCode != "" {
		return c.CourseCode
	}
	return c.CourseName
}

func hasEarlyMorning(slots []schedule.Slot) bool {
	const earlyMask uint16 = (1 << 1) | (1 << 2)
	for _, s := range slots {
		if s.PeriodMask&earlyMask != 0 {
			return true
		}
	}
	return false
}

func conflictsAny(a, b []schedule.Slot) bool {
	for _, sa := range a {
		for _, sb := range b {
			if sa.DayOfWeek == sb.DayOfWeek && (sa.WeekMask&sb.WeekMask) != 0 && (sa.PeriodMask&sb.PeriodMask) != 0 {
				return true
			}
		}
	}
	return false
}

// bayesianScore shrinks low-sample ratings toward prior=3.3 so a 1-review 5.0 doesn't beat a 70-review 4.8.
func bayesianScore(b reputation.MatchBadge) float64 {
	const prior = 3.3
	const m = 4.0
	if b.Score == nil {
		return prior - 0.1
	}
	n := float64(b.SampleCount)
	if n <= 0 {
		n = 1
	}
	if b.LowSample {
		n = math.Min(n, 1)
	}
	raw := (n/(n+m))*(*b.Score) + (m/(n+m))*prior
	if b.MatchLevel == reputation.MatchTeacherOnly {
		raw -= 0.15
	} else if b.MatchLevel == reputation.MatchCourseOnly {
		raw -= 0.25
	}
	if b.TeacherBlackWarning {
		raw -= 1.2
	}
	return raw
}

func scoreCandidate(strategy string, c cand, usedDayMask uint8) float64 {
	gap := float64(c.planTag.Priority)
	rep := c.smoothScore
	seatBonus := 0.0
	if c.course.Seats > 0 {
		seatBonus = math.Min(float64(c.course.Seats)/30.0, 1.0)
	}
	earlyPenalty := 0.0
	if c.isEarly {
		earlyPenalty = 1.0
	}
	newDays := countBits(c.dayMask &^ usedDayMask)

	switch strategy {
	case StrategyReputationFirst:
		return rep*25.0 + gap*0.6 + seatBonus*4.0 - earlyPenalty*8.0
	case StrategyCompactNoMorning:
		return gap*0.65 + rep*10.0 + seatBonus*3.0 - earlyPenalty*40.0 - float64(newDays)*12.0
	default: // gap_first
		return gap*1.4 + rep*8.0 + seatBonus*10.0 - earlyPenalty*6.0 - float64(newDays)*2.0
	}
}

func countBits(x uint8) int {
	n := 0
	for x != 0 {
		n += int(x & 1)
		x >>= 1
	}
	return n
}

type beamState struct {
	items     []cand
	usedCodes map[string]bool
	slots     []schedule.Slot
	dayMask   uint8
	credits   float64
	score     float64
}

func beamSearch(strategy string, targetCredits float64, cands []cand, locked map[string]bool, baseDayMask uint8) []cand {
	if len(cands) == 0 {
		return nil
	}
	const beamWidth = 40
	const maxPicks = 8

	// Keep top candidates per course group (best 3 sections) so search stays <50ms.
	byGroup := map[string][]cand{}
	for _, c := range cands {
		k := courseGroupKey(c.course)
		byGroup[k] = append(byGroup[k], c)
	}
	pool := make([]cand, 0, len(byGroup)*2)
	for _, list := range byGroup {
		sort.Slice(list, func(i, j int) bool {
			return scoreCandidate(strategy, list[i], baseDayMask) > scoreCandidate(strategy, list[j], baseDayMask)
		})
		limit := min(len(list), 2)
		for i := 0; i < limit; i++ {
			pool = append(pool, list[i])
		}
	}
	sort.Slice(pool, func(i, j int) bool {
		li := locked[pool[i].course.ClassID]
		lj := locked[pool[j].course.ClassID]
		if li != lj {
			return li
		}
		return scoreCandidate(strategy, pool[i], baseDayMask) > scoreCandidate(strategy, pool[j], baseDayMask)
	})
	if len(pool) > 48 {
		pool = pool[:48]
	}

	initState := beamState{
		usedCodes: map[string]bool{},
		dayMask:   baseDayMask,
	}
	for _, c := range pool {
		if !locked[c.course.ClassID] {
			continue
		}
		k := courseGroupKey(c.course)
		if initState.usedCodes[k] || conflictsAny(c.slots, initState.slots) {
			continue
		}
		initState.usedCodes[k] = true
		initState.items = append(initState.items, c)
		initState.slots = append(initState.slots, c.slots...)
		initState.dayMask |= c.dayMask
		initState.credits += c.course.CreditsNum
		initState.score += scoreCandidate(strategy, c, baseDayMask)
	}

	beam := []beamState{initState}
	best := initState

	for depth := len(initState.items); depth < maxPicks; depth++ {
		next := make([]beamState, 0, beamWidth*2)
		for _, st := range beam {
			if st.credits >= targetCredits-0.01 {
				continue
			}
			for _, c := range pool {
				k := courseGroupKey(c.course)
				if st.usedCodes[k] {
					continue
				}
				if st.credits+c.course.CreditsNum > targetCredits+2.0 {
					continue
				}
				if conflictsAny(c.slots, st.slots) {
					continue
				}
				nc := make(map[string]bool, len(st.usedCodes)+1)
				for uk, uv := range st.usedCodes {
					nc[uk] = uv
				}
				nc[k] = true
				ns := beamState{
					items:     append(append([]cand(nil), st.items...), c),
					usedCodes: nc,
					slots:     append(append([]schedule.Slot(nil), st.slots...), c.slots...),
					dayMask:   st.dayMask | c.dayMask,
					credits:   st.credits + c.course.CreditsNum,
					score:     st.score + scoreCandidate(strategy, c, st.dayMask),
				}
				next = append(next, ns)
				if isBetterFinal(ns, best, targetCredits) {
					best = ns
				}
			}
		}
		if len(next) == 0 {
			break
		}
		sort.Slice(next, func(i, j int) bool { return next[i].score > next[j].score })
		if len(next) > beamWidth {
			next = next[:beamWidth]
		}
		beam = next
	}
	return best.items
}

func isBetterFinal(a, b beamState, target float64) bool {
	if len(b.items) == 0 {
		return len(a.items) > 0
	}
	aHits := a.credits >= target-0.5
	bHits := b.credits >= target-0.5
	if aHits != bHits {
		return aHits
	}
	return a.score > b.score
}

func planSignature(items []cand) string {
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.course.ClassID
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

func buildPlan(strategy, title, desc string, items []cand, byGroup map[string][]cand) Plan {
	p := Plan{
		Strategy:    strategy,
		Title:       title,
		Description: desc,
		Items:       make([]RecommendedItem, 0, len(items)),
	}
	scoreSum := 0.0
	scoreN := 0
	for _, it := range items {
		p.TotalCredits += it.course.CreditsNum
		if it.isEarly {
			p.EarlyCount++
		}
		if it.planTag.Priority > 0 {
			p.GapCovered++
		}
		if it.hasRep && it.rep.Score != nil {
			scoreSum += *it.rep.Score
			scoreN++
		}
		var repPtr *reputation.MatchBadge
		if it.hasRep {
			cp := it.rep
			repPtr = &cp
		}
		backups := buildBackups(it, byGroup[courseGroupKey(it.course)])
		p.Items = append(p.Items, RecommendedItem{
			ClassID:     it.course.ClassID,
			Endpoint:    it.course.Endpoint,
			CourseCode:  it.course.CourseCode,
			CourseName:  it.course.CourseName,
			Teacher:     it.course.Teacher,
			ScheduleRaw: it.course.ScheduleRaw,
			Room:        it.course.Room,
			Campus:      it.course.Campus,
			CreditsNum:  it.course.CreditsNum,
			Module:      it.course.Module,
			Seats:       it.course.Seats,
			Capacity:    it.course.Capacity,
			Reason:      buildReason(it),
			PlanTag:     it.planTag,
			Reputation:  repPtr,
			Backups:     backups,
		})
	}
	p.TotalCredits = math.Round(p.TotalCredits*10) / 10
	if scoreN > 0 {
		p.AvgScore = math.Round((scoreSum/float64(scoreN))*100) / 100
	}
	return p
}

func buildBackups(primary cand, group []cand) []BackupOption {
	var alts []cand
	for _, c := range group {
		if c.course.ClassID == primary.course.ClassID {
			continue
		}
		alts = append(alts, c)
	}
	sort.Slice(alts, func(i, j int) bool {
		if alts[i].smoothScore != alts[j].smoothScore {
			return alts[i].smoothScore > alts[j].smoothScore
		}
		return alts[i].course.Seats > alts[j].course.Seats
	})
	limit := min(len(alts), 2)
	out := make([]BackupOption, 0, limit)
	for i := 0; i < limit; i++ {
		a := alts[i]
		out = append(out, BackupOption{
			ClassID:     a.course.ClassID,
			Endpoint:    a.course.Endpoint,
			Teacher:     a.course.Teacher,
			ScheduleRaw: a.course.ScheduleRaw,
			Seats:       a.course.Seats,
			Score:       a.rep.Score,
			Tier:        a.rep.Tier,
		})
	}
	return out
}

func buildReason(it cand) string {
	var parts []string
	if it.planTag.Label != "" {
		parts = append(parts, it.planTag.Label)
	}
	if it.hasRep && it.rep.Tier == reputation.TierRed {
		parts = append(parts, "红榜优选")
	}
	if !it.isEarly {
		parts = append(parts, "无早八")
	}
	if it.course.Seats > 0 {
		parts = append(parts, "当前有余量")
	} else {
		parts = append(parts, "可挂捡漏")
	}
	return strings.Join(parts, " · ")
}
