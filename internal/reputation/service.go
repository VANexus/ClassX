package reputation

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"socl-x/internal/store"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

const previewTTL = 10 * time.Minute

type cachedEntry struct {
	doc           EncryptedEntryDoc
	payload       EntryPayload
	tier          string
	sampleCount   int
	lowSample     bool
	attTag        string
	examTag       string
	gradeTag      string
	normCourse    string
	normTeachers  []string
	teacherJoined string
}

type indexSnapshot struct {
	courseAliases  map[string]string
	teacherAliases map[string]string
	aliases        []AliasView

	byID      map[string]*cachedEntry
	byPair    map[string]*cachedEntry
	byTeacher map[string][]*cachedEntry
	byCourse  map[string][]*cachedEntry
	all       []*cachedEntry

	boards   []string
	campuses []string
	stats    ReputationStats
	degraded bool
}

type cachedPreview struct {
	expiresAt int64
	preview   ImportPreview
	incoming  []EntryPayload
}

type Service struct {
	store  Store
	cipher *Cipher
	snap   atomic.Pointer[indexSnapshot]

	previewMu sync.Mutex
	previews  map[string]*cachedPreview

	writeMu sync.Mutex
}

func NewService(store Store, cipher *Cipher) *Service {
	svc := &Service{
		store:    store,
		cipher:   cipher,
		previews: make(map[string]*cachedPreview),
	}
	svc.snap.Store(&indexSnapshot{
		courseAliases:  map[string]string{},
		teacherAliases: map[string]string{},
		byID:           map[string]*cachedEntry{},
		byPair:         map[string]*cachedEntry{},
		byTeacher:      map[string][]*cachedEntry{},
		byCourse:       map[string][]*cachedEntry{},
		degraded:       store == nil || cipher == nil,
	})
	return svc
}

func (s *Service) Degraded() bool {
	return s.snap.Load().degraded
}

func (s *Service) Reload(ctx context.Context) error {
	if s.store == nil || s.cipher == nil {
		return errors.New("reputation store unavailable")
	}
	rawAliases, err := s.store.ListEncryptedAliases(ctx)
	if err != nil {
		s.markDegraded()
		return err
	}
	rawEntries, err := s.store.ListAllEncryptedEntries(ctx)
	if err != nil {
		s.markDegraded()
		return err
	}

	courseAliases := make(map[string]string)
	teacherAliases := make(map[string]string)
	aliasViews := make([]AliasView, 0, len(rawAliases))
	for _, doc := range rawAliases {
		var ap AliasPayload
		if err := s.cipher.DecryptJSON(doc.PayloadCiphertext, &ap); err != nil {
			continue
		}
		if ap.Kind == AliasCourse {
			courseAliases[normalizeCourseRaw(ap.From)] = normalizeCourseRaw(ap.To)
		} else if ap.Kind == AliasTeacher {
			teacherAliases[normalizeTeacherToken(ap.From)] = normalizeTeacherToken(ap.To)
		}
		aliasViews = append(aliasViews, AliasView{
			AliasID:   doc.AliasID,
			Kind:      ap.Kind,
			From:      ap.From,
			To:        ap.To,
			Note:      ap.Note,
			UpdatedAt: doc.UpdatedAt,
			UpdatedBy: doc.UpdatedBy,
		})
	}
	sort.Slice(aliasViews, func(i, j int) bool {
		if aliasViews[i].Kind != aliasViews[j].Kind {
			return aliasViews[i].Kind < aliasViews[j].Kind
		}
		return aliasViews[i].From < aliasViews[j].From
	})

	snap := &indexSnapshot{
		courseAliases:  courseAliases,
		teacherAliases: teacherAliases,
		aliases:        aliasViews,
		byID:           make(map[string]*cachedEntry, len(rawEntries)),
		byPair:         make(map[string]*cachedEntry, len(rawEntries)),
		byTeacher:      make(map[string][]*cachedEntry),
		byCourse:       make(map[string][]*cachedEntry),
		all:            make([]*cachedEntry, 0, len(rawEntries)),
	}

	boardSet := make(map[string]bool)
	campusSet := make(map[string]bool)
	for _, doc := range rawEntries {
		var p EntryPayload
		if err := s.cipher.DecryptJSON(doc.PayloadCiphertext, &p); err != nil {
			continue
		}
		sampleCount, lowSample, attTag, examTag, gradeTag := ExtractTagsAndSample(p.StatsSummary, p.Attendance, p.ExamMode, p.Grading)
		normCourse := NormalizeCourseName(p.CourseName, courseAliases)
		normTeachers := NormalizeTeachers(p.TeacherName, teacherAliases)
		sort.Strings(normTeachers)
		ce := &cachedEntry{
			doc:           doc,
			payload:       p,
			tier:          ComputeTier(p.Score),
			sampleCount:   sampleCount,
			lowSample:     lowSample,
			attTag:        attTag,
			examTag:       examTag,
			gradeTag:      gradeTag,
			normCourse:    normCourse,
			normTeachers:  normTeachers,
			teacherJoined: strings.Join(normTeachers, ","),
		}
		snap.byID[doc.EntryID] = ce
		snap.all = append(snap.all, ce)
		if p.Board != "" {
			boardSet[p.Board] = true
		}
		if p.Campus != "" {
			campusSet[p.Campus] = true
		}
		snap.stats.Total++
		if doc.ManualEdited {
			snap.stats.ManualCount++
		}
		switch doc.Status {
		case StatusActive:
			snap.stats.Active++
		case StatusHidden:
			snap.stats.Hidden++
		}
		switch ce.tier {
		case TierRed:
			snap.stats.Red++
		case TierNeutral:
			snap.stats.Neutral++
		case TierBlack:
			snap.stats.Black++
		default:
			snap.stats.Unrated++
		}

		if doc.Status != StatusActive {
			continue
		}
		if normCourse != "" && len(normTeachers) > 0 {
			for _, t := range normTeachers {
				key := pairKey(normCourse, t)
				if prev := snap.byPair[key]; prev == nil || preferEntry(ce, prev) {
					snap.byPair[key] = ce
				}
			}
		}
		for _, t := range normTeachers {
			snap.byTeacher[t] = append(snap.byTeacher[t], ce)
		}
		if normCourse != "" {
			snap.byCourse[normCourse] = append(snap.byCourse[normCourse], ce)
		}
	}

	sort.Slice(snap.all, func(i, j int) bool {
		return compareByScoreDesc(snap.all[i], snap.all[j])
	})
	for k := range snap.byTeacher {
		sort.Slice(snap.byTeacher[k], func(i, j int) bool {
			return compareByScoreDesc(snap.byTeacher[k][i], snap.byTeacher[k][j])
		})
	}
	for k := range snap.byCourse {
		sort.Slice(snap.byCourse[k], func(i, j int) bool {
			return compareByScoreDesc(snap.byCourse[k][i], snap.byCourse[k][j])
		})
	}

	snap.boards = sortedKeys(boardSet)
	snap.campuses = sortedKeys(campusSet)
	s.snap.Store(snap)
	return nil
}

func (s *Service) markDegraded() {
	cur := s.snap.Load()
	cp := *cur
	cp.degraded = true
	s.snap.Store(&cp)
}

func pairKey(normCourse, normTeacher string) string {
	return normCourse + "\x00" + normTeacher
}

func compareByScoreDesc(a, b *cachedEntry) bool {
	as := a.payload.Score != nil
	bs := b.payload.Score != nil
	if as != bs {
		return as
	}
	if as && bs && *a.payload.Score != *b.payload.Score {
		return *a.payload.Score > *b.payload.Score
	}
	if a.sampleCount != b.sampleCount {
		return a.sampleCount > b.sampleCount
	}
	return a.payload.CourseName < b.payload.CourseName
}

func preferEntry(cand, prev *cachedEntry) bool {
	if (cand.payload.Score != nil) != (prev.payload.Score != nil) {
		return cand.payload.Score != nil
	}
	if cand.sampleCount != prev.sampleCount {
		return cand.sampleCount > prev.sampleCount
	}
	return cand.doc.UpdatedAt > prev.doc.UpdatedAt
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *Service) teacherHasBlackWarning(snap *indexSnapshot, teachers []string) bool {
	for _, t := range teachers {
		for _, ce := range snap.byTeacher[t] {
			if ce.tier == TierBlack {
				return true
			}
		}
	}
	return false
}

// MatchCourse performs 3-tier matching: exact(course+teacher) -> teacher_only -> course_only.
func (s *Service) MatchCourse(courseName, teacher string) MatchBadge {
	snap := s.snap.Load()
	if snap == nil || len(snap.all) == 0 {
		return MatchBadge{MatchLevel: MatchNone, Tier: TierUnrated}
	}
	normCourse := NormalizeCourseName(courseName, snap.courseAliases)
	normTeachers := NormalizeTeachers(teacher, snap.teacherAliases)
	blackWarn := s.teacherHasBlackWarning(snap, normTeachers)

	// 1. Exact course + teacher
	if normCourse != "" {
		for _, t := range normTeachers {
			if ce, ok := snap.byPair[pairKey(normCourse, t)]; ok {
				return badgeFrom(ce, MatchExact, blackWarn, "")
			}
		}
	}
	// 2. Teacher-only fallback (pick best rated entry, or black warning entry if any)
	var teacherBest *cachedEntry
	for _, t := range normTeachers {
		list := snap.byTeacher[t]
		if len(list) == 0 {
			continue
		}
		for _, ce := range list {
			if ce.tier == TierBlack {
				return badgeFrom(ce, MatchTeacherOnly, true, "同教师其他课程存在避雷记录")
			}
		}
		if teacherBest == nil || preferEntry(list[0], teacherBest) {
			teacherBest = list[0]
		}
	}
	if teacherBest != nil {
		return badgeFrom(teacherBest, MatchTeacherOnly, blackWarn, "同教师参考（非本课）")
	}
	// 3. Course-only fallback
	if normCourse != "" && len(snap.byCourse[normCourse]) > 0 {
		return badgeFrom(snap.byCourse[normCourse][0], MatchCourseOnly, blackWarn, "同课程参考（不同教师）")
	}
	return MatchBadge{
		MatchLevel:          MatchNone,
		Tier:                TierUnrated,
		TeacherBlackWarning: blackWarn,
	}
}

func badgeFrom(ce *cachedEntry, level string, blackWarn bool, note string) MatchBadge {
	var scoreCopy *float64
	if ce.payload.Score != nil {
		v := *ce.payload.Score
		scoreCopy = &v
	}
	return MatchBadge{
		EntryID:             ce.doc.EntryID,
		MatchLevel:          level,
		Tier:                ce.tier,
		Score:               scoreCopy,
		LowSample:           ce.lowSample,
		SampleCount:         ce.sampleCount,
		AttendanceTag:       ce.attTag,
		ExamTag:             ce.examTag,
		GradingTag:          ce.gradeTag,
		TeacherBlackWarning: blackWarn || ce.tier == TierBlack,
		MatchNote:           note,
	}
}

func (s *Service) GetPublicDetail(entryID string) (*EntryDetail, bool) {
	snap := s.snap.Load()
	ce, ok := snap.byID[entryID]
	if !ok || ce.doc.Status != StatusActive {
		return nil, false
	}
	otherCount := 0
	seen := map[string]bool{ce.doc.EntryID: true}
	for _, t := range ce.normTeachers {
		for _, item := range snap.byTeacher[t] {
			if !seen[item.doc.EntryID] {
				seen[item.doc.EntryID] = true
				otherCount++
			}
		}
	}
	return &EntryDetail{
		EntryID:             ce.doc.EntryID,
		Tier:                ce.tier,
		LowSample:           ce.lowSample,
		SampleCount:         ce.sampleCount,
		AttendanceTag:       ce.attTag,
		ExamTag:             ce.examTag,
		GradingTag:          ce.gradeTag,
		TeacherBlackWarning: s.teacherHasBlackWarning(snap, ce.normTeachers) || ce.tier == TierBlack,
		OtherTeacherCount:   otherCount,
		UpdatedAt:           ce.doc.UpdatedAt,
		Payload:             ce.payload,
	}, true
}

func (s *Service) AdminGet(entryID string) (*AdminEntryView, bool) {
	snap := s.snap.Load()
	ce, ok := snap.byID[entryID]
	if !ok {
		return nil, false
	}
	return adminViewOf(ce), true
}

func adminViewOf(ce *cachedEntry) *AdminEntryView {
	return &AdminEntryView{
		EntryID:      ce.doc.EntryID,
		Status:       ce.doc.Status,
		ManualEdited: ce.doc.ManualEdited,
		Tier:         ce.tier,
		LowSample:    ce.lowSample,
		SampleCount:  ce.sampleCount,
		Version:      ce.doc.Version,
		CreatedAt:    ce.doc.CreatedAt,
		UpdatedAt:    ce.doc.UpdatedAt,
		UpdatedBy:    ce.doc.UpdatedBy,
		Payload:      ce.payload,
	}
}

func (s *Service) AdminSearch(q AdminQuery) AdminListResult {
	snap := s.snap.Load()
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 || q.PageSize > 100 {
		q.PageSize = 25
	}
	kw := strings.ToLower(strings.TrimSpace(q.Query))
	filtered := make([]*cachedEntry, 0, len(snap.all))
	for _, ce := range snap.all {
		if q.Status != "" && q.Status != "all" && ce.doc.Status != q.Status {
			continue
		}
		if q.Tier != "" && q.Tier != "all" && ce.tier != q.Tier {
			continue
		}
		if q.Campus != "" && q.Campus != "all" && ce.payload.Campus != q.Campus {
			continue
		}
		if q.Board != "" && q.Board != "all" && ce.payload.Board != q.Board {
			continue
		}
		if q.ManualOnly && !ce.doc.ManualEdited {
			continue
		}
		if kw != "" {
			if !strings.Contains(strings.ToLower(ce.payload.CourseName), kw) &&
				!strings.Contains(strings.ToLower(ce.payload.TeacherName), kw) &&
				!strings.Contains(strings.ToLower(ce.payload.Board), kw) &&
				!strings.Contains(strings.ToLower(ce.payload.Reasons), kw) {
				continue
			}
		}
		filtered = append(filtered, ce)
	}
	total := len(filtered)
	start := (q.Page - 1) * q.PageSize
	if start > total {
		start = total
	}
	end := min(start+q.PageSize, total)
	items := make([]AdminEntryView, 0, end-start)
	for _, ce := range filtered[start:end] {
		items = append(items, *adminViewOf(ce))
	}
	return AdminListResult{
		Items:    items,
		Total:    total,
		Page:     q.Page,
		PageSize: q.PageSize,
		Boards:   snap.boards,
		Campuses: snap.campuses,
		Stats:    snap.stats,
	}
}

func (s *Service) sealEntryDoc(entryID, status string, manualEdited bool, version, createdAt, updatedAt int64, actor string, p EntryPayload, snap *indexSnapshot) (EncryptedEntryDoc, error) {
	normCourse := NormalizeCourseName(p.CourseName, snap.courseAliases)
	normTeachers := NormalizeTeachers(p.TeacherName, snap.teacherAliases)
	sort.Strings(normTeachers)
	pairVal := pairKey(normCourse, strings.Join(normTeachers, ","))
	pairHMAC := s.cipher.BlindIndex("pair", pairVal)
	courseHMAC := s.cipher.BlindIndex("course", normCourse)
	tHMACs := make([]string, 0, len(normTeachers))
	for _, t := range normTeachers {
		tHMACs = append(tHMACs, s.cipher.BlindIndex("teacher", t))
	}
	ct, err := s.cipher.EncryptJSON(p)
	if err != nil {
		return EncryptedEntryDoc{}, err
	}
	return EncryptedEntryDoc{
		EntryID:           entryID,
		PairHMAC:          pairHMAC,
		CourseHMAC:        courseHMAC,
		TeacherHMACs:      tHMACs,
		Status:            status,
		ManualEdited:      manualEdited,
		PayloadCiphertext: ct,
		Version:           version,
		CreatedAt:         createdAt,
		UpdatedAt:         updatedAt,
		UpdatedBy:         actor,
	}, nil
}

func (s *Service) writeAudit(ctx context.Context, entryID, action string, actor Actor, summary string, nowMs int64) {
	ct, err := s.cipher.EncryptJSON(AuditPayload{Summary: summary})
	if err != nil {
		return
	}
	_ = s.store.AppendEncryptedAudit(ctx, EncryptedAuditDoc{
		LogID:             uuid.NewString(),
		EntryID:           entryID,
		Action:            action,
		ActorID:           actor.ID,
		ActorName:         actor.Name,
		SummaryCiphertext: ct,
		AtMS:              nowMs,
	})
}

func (s *Service) AdminCreate(ctx context.Context, p EntryPayload, actor Actor) (*AdminEntryView, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	p.CourseName = strings.TrimSpace(p.CourseName)
	p.TeacherName = strings.TrimSpace(p.TeacherName)
	if p.CourseName == "" {
		return nil, errors.New("课程名称不能为空")
	}
	if p.Score != nil && (*p.Score < 0 || *p.Score > 5) {
		return nil, errors.New("推荐指数需在 0–5 之间")
	}
	now := time.Now().UnixMilli()
	snap := s.snap.Load()
	entryID := uuid.NewString()
	doc, err := s.sealEntryDoc(entryID, StatusActive, true, 1, now, now, actor.Name, p, snap)
	if err != nil {
		return nil, err
	}
	for _, existing := range snap.all {
		if existing.doc.Status != StatusDeleted && existing.doc.PairHMAC == doc.PairHMAC {
			return nil, errors.New("已存在相同「课程 + 教师」的口碑记录，请直接编辑原记录")
		}
	}
	if err := s.store.UpsertEncryptedEntry(ctx, doc); err != nil {
		return nil, err
	}
	s.writeAudit(ctx, entryID, "create", actor, fmt.Sprintf("新增口碑：%s / %s", p.CourseName, p.TeacherName), now)
	_ = s.Reload(ctx)
	view, _ := s.AdminGet(entryID)
	return view, nil
}

func (s *Service) AdminUpdate(ctx context.Context, entryID string, p EntryPayload, status string, actor Actor) (*AdminEntryView, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	snap := s.snap.Load()
	cur, ok := snap.byID[entryID]
	if !ok {
		return nil, errors.New("口碑记录不存在")
	}
	p.CourseName = strings.TrimSpace(p.CourseName)
	p.TeacherName = strings.TrimSpace(p.TeacherName)
	if p.CourseName == "" {
		return nil, errors.New("课程名称不能为空")
	}
	if p.Score != nil && (*p.Score < 0 || *p.Score > 5) {
		return nil, errors.New("推荐指数需在 0–5 之间")
	}
	if status == "" {
		status = cur.doc.Status
	}
	if status != StatusActive && status != StatusHidden && status != StatusDeleted {
		return nil, errors.New("无效状态")
	}
	now := time.Now().UnixMilli()
	doc, err := s.sealEntryDoc(entryID, status, true, cur.doc.Version+1, cur.doc.CreatedAt, now, actor.Name, p, snap)
	if err != nil {
		return nil, err
	}
	if status != StatusDeleted {
		for _, existing := range snap.all {
			if existing.doc.EntryID != entryID && existing.doc.Status != StatusDeleted && existing.doc.PairHMAC == doc.PairHMAC {
				return nil, errors.New("修改后的「课程 + 教师」与另一条口碑重复，请合并或改用别名映射")
			}
		}
	}
	if err := s.store.UpsertEncryptedEntry(ctx, doc); err != nil {
		return nil, err
	}
	s.writeAudit(ctx, entryID, "update", actor, fmt.Sprintf("编辑口碑：%s / %s (状态=%s)", p.CourseName, p.TeacherName, status), now)
	_ = s.Reload(ctx)
	if status == StatusDeleted {
		return nil, nil
	}
	view, _ := s.AdminGet(entryID)
	return view, nil
}

func (s *Service) AdminSetStatus(ctx context.Context, entryID, status string, actor Actor) error {
	snap := s.snap.Load()
	cur, ok := snap.byID[entryID]
	if !ok {
		return errors.New("口碑记录不存在")
	}
	_, err := s.AdminUpdate(ctx, entryID, cur.payload, status, actor)
	return err
}

func canonicalPairFromPayload(p EntryPayload, snap *indexSnapshot) string {
	nc := NormalizeCourseName(p.CourseName, snap.courseAliases)
	ts := NormalizeTeachers(p.TeacherName, snap.teacherAliases)
	sort.Strings(ts)
	return pairKey(nc, strings.Join(ts, ","))
}

func diffFields(a, b EntryPayload) []string {
	var changed []string
	if a.Board != b.Board {
		changed = append(changed, "板块")
	}
	if !scoreEqual(a.Score, b.Score) {
		changed = append(changed, "评分")
	}
	if a.StatsSummary != b.StatsSummary {
		changed = append(changed, "评价统计")
	}
	if a.Campus != b.Campus {
		changed = append(changed, "校区")
	}
	if a.Reasons != b.Reasons {
		changed = append(changed, "评价原因")
	}
	if a.Attendance != b.Attendance {
		changed = append(changed, "考勤")
	}
	if a.ExamMode != b.ExamMode {
		changed = append(changed, "考试方式")
	}
	if a.Grading != b.Grading {
		changed = append(changed, "平时分")
	}
	return changed
}

func scoreEqual(a, b *float64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return math.Abs(*a-*b) < 1e-6
}

func (s *Service) AdminPreviewExcel(raw []byte) (*ImportPreview, error) {
	entries, warnings, err := ParseExcelBytes(raw)
	if err != nil {
		return nil, err
	}
	snap := s.snap.Load()
	existingByPair := make(map[string]*cachedEntry, len(snap.all))
	for _, ce := range snap.all {
		existingByPair[canonicalPairFromPayload(ce.payload, snap)] = ce
	}

	preview := &ImportPreview{
		TotalRows:   len(entries),
		InvalidRows: warnings,
		Items:       make([]ImportDiffItem, 0, min(len(entries), 300)),
		ExpiresAt:   time.Now().Add(previewTTL).UnixMilli(),
	}

	seenIncoming := make(map[string]bool, len(entries))
	deduped := make([]EntryPayload, 0, len(entries))
	for _, p := range entries {
		key := canonicalPairFromPayload(p, snap)
		if seenIncoming[key] {
			continue
		}
		seenIncoming[key] = true
		deduped = append(deduped, p)
		cur, exists := existingByPair[key]
		if !exists {
			preview.AddedCount++
			if len(preview.Items) < 300 {
				preview.Items = append(preview.Items, ImportDiffItem{
					Kind:        DiffAdded,
					CourseName:  p.CourseName,
					TeacherName: p.TeacherName,
					NewScore:    p.Score,
				})
			}
			continue
		}
		cf := diffFields(cur.payload, p)
		if len(cf) == 0 {
			preview.UnchangedCount++
			continue
		}
		kind := DiffChanged
		if cur.doc.ManualEdited {
			kind = DiffManualConflict
			preview.ConflictCount++
		} else {
			preview.ChangedCount++
		}
		if len(preview.Items) < 300 {
			preview.Items = append(preview.Items, ImportDiffItem{
				Kind:          kind,
				EntryID:       cur.doc.EntryID,
				CourseName:    p.CourseName,
				TeacherName:   p.TeacherName,
				OldScore:      cur.payload.Score,
				NewScore:      p.Score,
				ChangedFields: cf,
			})
		}
	}

	tokBytes := make([]byte, 16)
	_, _ = rand.Read(tokBytes)
	token := hex.EncodeToString(tokBytes)
	preview.PreviewToken = token

	s.previewMu.Lock()
	now := time.Now().UnixMilli()
	for k, v := range s.previews {
		if v.expiresAt < now {
			delete(s.previews, k)
		}
	}
	s.previews[token] = &cachedPreview{
		expiresAt: preview.ExpiresAt,
		preview:   *preview,
		incoming:  deduped,
	}
	s.previewMu.Unlock()
	return preview, nil
}

func (s *Service) AdminApplyImport(ctx context.Context, token string, overwriteManual bool, actor Actor) (*ImportApplyResult, error) {
	s.previewMu.Lock()
	cp, ok := s.previews[token]
	if ok && cp.expiresAt < time.Now().UnixMilli() {
		delete(s.previews, token)
		ok = false
	}
	if ok {
		delete(s.previews, token)
	}
	s.previewMu.Unlock()
	if !ok {
		return nil, errors.New("导入预览已过期，请重新上传 Excel")
	}
	return s.applyEntries(ctx, cp.incoming, overwriteManual, actor, "import_apply")
}

func (s *Service) ImportEntriesDirect(ctx context.Context, entries []EntryPayload, overwriteManual bool, actor Actor) (*ImportApplyResult, error) {
	return s.applyEntries(ctx, entries, overwriteManual, actor, "cli_import")
}

func (s *Service) applyEntries(ctx context.Context, entries []EntryPayload, overwriteManual bool, actor Actor, action string) (*ImportApplyResult, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	snap := s.snap.Load()
	existingByPair := make(map[string]*cachedEntry, len(snap.all))
	for _, ce := range snap.all {
		existingByPair[canonicalPairFromPayload(ce.payload, snap)] = ce
	}

	now := time.Now().UnixMilli()
	res := &ImportApplyResult{}
	docs := make([]EncryptedEntryDoc, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	seenHMAC := make(map[string]bool, len(entries))
	for _, p := range entries {
		key := canonicalPairFromPayload(p, snap)
		if seen[key] {
			continue
		}
		seen[key] = true
		cur, exists := existingByPair[key]
		if !exists {
			doc, err := s.sealEntryDoc(uuid.NewString(), StatusActive, false, 1, now, now, actor.Name, p, snap)
			if err != nil {
				return nil, err
			}
			if seenHMAC[doc.PairHMAC] {
				continue
			}
			seenHMAC[doc.PairHMAC] = true
			docs = append(docs, doc)
			res.Added++
			continue
		}
		if len(diffFields(cur.payload, p)) == 0 {
			res.Unchanged++
			continue
		}
		if cur.doc.ManualEdited && !overwriteManual {
			res.Skipped++
			continue
		}
		doc, err := s.sealEntryDoc(cur.doc.EntryID, cur.doc.Status, false, cur.doc.Version+1, cur.doc.CreatedAt, now, actor.Name, p, snap)
		if err != nil {
			return nil, err
		}
		if seenHMAC[doc.PairHMAC] {
			continue
		}
		seenHMAC[doc.PairHMAC] = true
		docs = append(docs, doc)
		res.Updated++
	}
	if err := s.store.BulkUpsertEncryptedEntries(ctx, docs); err != nil {
		return nil, err
	}
	s.writeAudit(ctx, "", action, actor, fmt.Sprintf("批量导入：新增 %d，更新 %d，跳过人工冲突 %d，未变 %d", res.Added, res.Updated, res.Skipped, res.Unchanged), now)
	if err := s.Reload(ctx); err != nil {
		return res, err
	}
	return res, nil
}

func (s *Service) AdminExportBackup(ctx context.Context, actor Actor) ([]byte, error) {
	snap := s.snap.Load()
	entries := make([]BackupEntry, 0, len(snap.all))
	for _, ce := range snap.all {
		entries = append(entries, BackupEntry{
			EntryID:      ce.doc.EntryID,
			Status:       ce.doc.Status,
			ManualEdited: ce.doc.ManualEdited,
			Payload:      ce.payload,
			UpdatedAt:    ce.doc.UpdatedAt,
			UpdatedBy:    ce.doc.UpdatedBy,
		})
	}
	aliases := make([]AliasPayload, 0, len(snap.aliases))
	for _, a := range snap.aliases {
		aliases = append(aliases, AliasPayload{Kind: a.Kind, From: a.From, To: a.To, Note: a.Note})
	}
	now := time.Now().UnixMilli()
	sealed, err := s.cipher.SealBackup(BackupBundle{
		Version:    1,
		ExportedAt: now,
		ExportedBy: actor.Name,
		Entries:    entries,
		Aliases:    aliases,
	})
	if err != nil {
		return nil, err
	}
	s.writeAudit(ctx, "", "export_backup", actor, fmt.Sprintf("导出密文灾备包（%d 条记录，%d 条别名）", len(entries), len(aliases)), now)
	return sealed, nil
}

func (s *Service) AdminRestoreBackup(ctx context.Context, raw []byte, actor Actor) (*ImportApplyResult, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	bundle, err := s.cipher.OpenBackup(raw)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	for _, ap := range bundle.Aliases {
		normFrom := normalizeAliasKey(ap.Kind, ap.From)
		if normFrom == "" {
			continue
		}
		ct, err := s.cipher.EncryptJSON(ap)
		if err != nil {
			continue
		}
		_ = s.store.UpsertEncryptedAlias(ctx, EncryptedAliasDoc{
			AliasID:           uuid.NewString(),
			Kind:              ap.Kind,
			FromHMAC:          s.cipher.BlindIndex("alias:"+ap.Kind, normFrom),
			PayloadCiphertext: ct,
			UpdatedAt:         now,
			UpdatedBy:         actor.Name,
		})
	}
	_ = s.Reload(ctx)
	snap := s.snap.Load()
	docs := make([]EncryptedEntryDoc, 0, len(bundle.Entries))
	for _, be := range bundle.Entries {
		id := be.EntryID
		if id == "" {
			id = uuid.NewString()
		}
		st := be.Status
		if st == "" {
			st = StatusActive
		}
		doc, err := s.sealEntryDoc(id, st, be.ManualEdited, 1, be.UpdatedAt, now, actor.Name, be.Payload, snap)
		if err != nil {
			return nil, err
		}
		docs = append(docs, doc)
	}
	if err := s.store.BulkUpsertEncryptedEntries(ctx, docs); err != nil {
		return nil, err
	}
	s.writeAudit(ctx, "", "restore_backup", actor, fmt.Sprintf("恢复密文灾备包（%d 条记录，%d 条别名）", len(docs), len(bundle.Aliases)), now)
	_ = s.Reload(ctx)
	return &ImportApplyResult{Added: len(docs)}, nil
}

func normalizeAliasKey(kind, from string) string {
	if kind == AliasCourse {
		return normalizeCourseRaw(from)
	}
	if kind == AliasTeacher {
		return normalizeTeacherToken(from)
	}
	return ""
}

func (s *Service) AdminListAliases() []AliasView {
	return s.snap.Load().aliases
}

func (s *Service) AdminUpsertAlias(ctx context.Context, ap AliasPayload, actor Actor) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	ap.From = strings.TrimSpace(ap.From)
	ap.To = strings.TrimSpace(ap.To)
	if (ap.Kind != AliasCourse && ap.Kind != AliasTeacher) || ap.From == "" || ap.To == "" {
		return errors.New("别名类型、原名与目标名均不能为空")
	}
	ct, err := s.cipher.EncryptJSON(ap)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	doc := EncryptedAliasDoc{
		AliasID:           uuid.NewString(),
		Kind:              ap.Kind,
		FromHMAC:          s.cipher.BlindIndex("alias:"+ap.Kind, normalizeAliasKey(ap.Kind, ap.From)),
		PayloadCiphertext: ct,
		UpdatedAt:         now,
		UpdatedBy:         actor.Name,
	}
	if err := s.store.UpsertEncryptedAlias(ctx, doc); err != nil {
		return err
	}
	s.writeAudit(ctx, "", "upsert_alias", actor, fmt.Sprintf("配置别名[%s]：%s -> %s", ap.Kind, ap.From, ap.To), now)
	return s.Reload(ctx)
}

func (s *Service) AdminDeleteAlias(ctx context.Context, aliasID string, actor Actor) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.store.DeleteEncryptedAlias(ctx, aliasID); err != nil {
		return err
	}
	s.writeAudit(ctx, "", "delete_alias", actor, fmt.Sprintf("删除别名 %s", aliasID), time.Now().UnixMilli())
	return s.Reload(ctx)
}

func (s *Service) AdminListAudit(ctx context.Context, limit int) ([]AuditView, error) {
	docs, err := s.store.ListEncryptedAudits(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]AuditView, 0, len(docs))
	for _, doc := range docs {
		var ap AuditPayload
		summary := ""
		if err := s.cipher.DecryptJSON(doc.SummaryCiphertext, &ap); err == nil {
			summary = ap.Summary
		}
		out = append(out, AuditView{
			LogID:     doc.LogID,
			EntryID:   doc.EntryID,
			Action:    doc.Action,
			ActorID:   doc.ActorID,
			ActorName: doc.ActorName,
			Summary:   summary,
			AtMS:      doc.AtMS,
		})
	}
	return out, nil
}

// AdminBatchMutate performs batch status or tier updates under writeMu without leaving plaintext in audits.
func (s *Service) AdminBatchMutate(ctx context.Context, ids []string, action, tierOverride string, actor Actor) (int, error) {
	if len(ids) == 0 {
		return 0, errors.New("请至少选择一条口碑记录")
	}
	if len(ids) > 200 {
		return 0, errors.New("单次批量操作最多 200 条")
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	snap := s.snap.Load()
	now := time.Now().UnixMilli()
	updated := 0
	for _, id := range ids {
		cur, ok := snap.byID[id]
		if !ok {
			continue
		}
		newStatus := cur.doc.Status
		newPayload := cur.payload
		switch action {
		case "hide":
			newStatus = StatusHidden
		case "restore":
			newStatus = StatusActive
		case "soft_delete":
			newStatus = StatusDeleted
		case "set_tier":
			switch tierOverride {
			case TierRed:
				v := 4.5
				newPayload.Score = &v
			case TierNeutral:
				v := 3.2
				newPayload.Score = &v
			case TierBlack:
				v := 1.8
				newPayload.Score = &v
			default:
				return updated, errors.New("无效的档位")
			}
		default:
			return 0, errors.New("不支持的批量操作")
		}
		doc, err := s.sealEntryDoc(cur.doc.EntryID, newStatus, true, cur.doc.Version+1, cur.doc.CreatedAt, now, actor.Name, newPayload, snap)
		if err != nil {
			return updated, err
		}
		if err := s.store.UpsertEncryptedEntry(ctx, doc); err != nil {
			return updated, err
		}
		updated++
	}
	s.writeAudit(ctx, "", "batch_"+action, actor, fmt.Sprintf("批量操作[%s]：%d 条记录", action, updated), now)
	if err := s.Reload(ctx); err != nil {
		return updated, err
	}
	return updated, nil
}

// AdminCatalogGapReport compares the live course catalog against the encrypted reputation index.
func (s *Service) AdminCatalogGapReport(courses []store.Course) GapReport {
	report := GapReport{
		TotalCourses: len(courses),
		Gaps:         []GapItem{},
	}
	seen := make(map[string]*GapItem)
	for _, c := range courses {
		badge := s.MatchCourse(c.CourseName, c.Teacher)
		switch badge.MatchLevel {
		case MatchExact:
			report.MatchedExact++
		case MatchTeacherOnly:
			report.MatchedTeacher++
		case MatchCourseOnly:
			report.MatchedCourse++
		default:
			report.UnmatchedCount++
		}
		key := c.CourseName + "\x00" + c.Teacher
		if badge.MatchLevel == MatchNone || badge.MatchLevel == "" {
			if item, ok := seen[key]; ok {
				item.ClassCount++
			} else {
				seen[key] = &GapItem{
					CourseName: c.CourseName,
					Teacher:    c.Teacher,
					Campus:     c.Campus,
					Category:   c.Category,
					ClassCount: 1,
					GapType:    "unmatched",
					MatchLevel: MatchNone,
				}
			}
		} else if badge.LowSample {
			report.LowSampleCount++
			if item, ok := seen[key]; ok {
				item.ClassCount++
			} else {
				seen[key] = &GapItem{
					CourseName:      c.CourseName,
					Teacher:         c.Teacher,
					Campus:          c.Campus,
					Category:        c.Category,
					ClassCount:      1,
					GapType:         "low_sample",
					MatchLevel:      badge.MatchLevel,
					ExistingEntryID: badge.EntryID,
					Score:           badge.Score,
					SampleCount:     badge.SampleCount,
				}
			}
		}
	}
	matched := report.MatchedExact + report.MatchedTeacher + report.MatchedCourse
	if report.TotalCourses > 0 {
		report.CoveragePct = math.Round(float64(matched)*1000/float64(report.TotalCourses)) / 10
	}
	for _, item := range seen {
		report.Gaps = append(report.Gaps, *item)
	}
	sort.Slice(report.Gaps, func(i, j int) bool {
		if report.Gaps[i].GapType != report.Gaps[j].GapType {
			return report.Gaps[i].GapType == "unmatched"
		}
		if report.Gaps[i].ClassCount != report.Gaps[j].ClassCount {
			return report.Gaps[i].ClassCount > report.Gaps[j].ClassCount
		}
		return report.Gaps[i].CourseName < report.Gaps[j].CourseName
	})
	if len(report.Gaps) > 300 {
		report.Gaps = report.Gaps[:300]
	}
	return report
}
