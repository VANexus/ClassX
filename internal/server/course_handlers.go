package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"time"

	"socl-x/internal/archive"
	"socl-x/internal/auth"
	"socl-x/internal/curriculum"
	"socl-x/internal/jwxt"
	"socl-x/internal/reputation"
	"socl-x/internal/schedule"
	"socl-x/internal/store"
)

func toStoreCourses(rows []jwxt.CourseRow) []store.Course {
	out := make([]store.Course, 0, len(rows))
	for _, r := range rows {
		if !allowedEndpoints[r.Endpoint] {
			continue
		}
		out = append(out, store.Course{
			ClassID:      r.ClassID,
			Category:     r.Category,
			Endpoint:     r.Endpoint,
			CourseCode:   r.CourseCode,
			CourseName:   r.CourseName,
			Teacher:      r.Teacher,
			ScheduleRaw:  r.ScheduleRaw,
			Room:         r.Room,
			Campus:       r.Campus,
			Credits:      r.Credits,
			CreditsNum:   r.CreditsNum,
			Module:       r.Module,
			CourseType:   r.CourseType,
			Capacity:     r.Capacity,
			Seats:        r.Seats,
			ConflictText: r.ConflictText,
			ObservedAt:   r.ObservedAt,
		})
	}
	return out
}

func (s *Server) enqueueCatalogSnapshot(ctx context.Context, term string, courses []store.Course, nowMs int64) {
	rawCourses, err := json.Marshal(courses)
	if err != nil {
		return
	}
	snap := archive.CatalogSnapshot{
		SelectionTerm: term,
		Count:         len(courses),
		Courses:       rawCourses,
		SyncedAt:      nowMs,
	}
	if payload, err := json.Marshal(snap); err == nil {
		_ = s.store.EnqueueOutbox(ctx, "catalog_snapshot", payload, nowMs)
	}
}

type courseWithSignals struct {
	store.Course
	Reputation *reputation.MatchBadge    `json:"reputation,omitempty"`
	PlanTag    *curriculum.CoursePlanTag `json:"planTag,omitempty"`
}

func (s *Server) handleListCourses(w http.ResponseWriter, r *http.Request) {
	courses, err := s.store.ListGlobalCourses(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "无法读取课程目录"})
		return
	}
	gs, _ := s.store.GetGlobalSettings(r.Context())
	var syncedAt int64
	term := jwxt.SelectionTerm
	if gs != nil {
		syncedAt = gs.CatalogSyncedAt
		if gs.SelectionTerm != "" {
			term = gs.SelectionTerm
		}
	}
	// Cache-only curriculum diagnostic (zero JWXT hits on catalog browse).
	var diag *curriculum.Diagnostic
	if s.curriculum != nil {
		if u, ok := auth.UserFromContext(r.Context()); ok && u != nil {
			prefs, _ := s.store.GetAcademicPrefs(r.Context(), u.ID)
			diag, _ = s.curriculum.GetDiagnostic(
				r.Context(), u.ID, u.Username, "", term, nil, courses, prefs, false, false, s.clk.NowUnixMs(),
			)
		}
	}
	out := make([]courseWithSignals, 0, len(courses))
	for _, c := range courses {
		item := courseWithSignals{Course: c}
		if s.rep != nil && !s.rep.Degraded() {
			badge := s.rep.MatchCourse(c.CourseName, c.Teacher)
			if badge.MatchLevel != reputation.MatchNone || badge.TeacherBlackWarning {
				b := badge
				item.Reputation = &b
			}
		}
		if diag != nil && diag.HasPlan {
			pt := curriculum.TagCourse(c, diag)
			if pt.Kind != curriculum.TagNone {
				p := pt
				item.PlanTag = &p
			}
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"courses":            out,
		"total":              len(out),
		"syncedAt":           syncedAt,
		"hasPlan":            diag != nil && diag.HasPlan,
		"reputationDegraded": s.rep == nil || s.rep.Degraded(),
	})
}

func (s *Server) handleCourseObservations(w http.ResponseWriter, r *http.Request) {
	classID := r.PathValue("classId")
	if classID == "" || s.archive == nil {
		writeJSON(w, http.StatusOK, map[string]any{"observations": []archive.SeatObservation{}})
		return
	}
	obs, err := s.archive.ListSeatObservations(r.Context(), classID, 100)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"observations": []archive.SeatObservation{}, "degraded": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"observations": obs})
}

func (s *Server) handleSyncCourses(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	acc, err := s.store.GetJwxtAccount(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请先连接教务系统"})
		return
	}
	cookie, err := s.vault.Decrypt(acc.SessionCookieCiphertext)
	if err != nil || cookie == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无有效教务会话"})
		return
	}
	rows, err := s.jwxt.SyncCourses(r.Context(), "__global__", cookie)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "同步课程失败"})
		return
	}
	courses := toStoreCourses(rows)
	now := s.clk.NowUnixMs()
	if err := s.store.ReplaceGlobalCourses(r.Context(), courses, now); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存课程目录失败"})
		return
	}
	term := jwxt.SelectionTerm
	if gs, e := s.store.GetGlobalSettings(r.Context()); e == nil && gs.SelectionTerm != "" {
		term = gs.SelectionTerm
	}
	s.markCatalogSynced(r.Context(), now)
	s.enqueueCatalogSnapshot(r.Context(), term, courses, now)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(courses), "syncedAt": now})
}

func (s *Server) handleImportSample(w http.ResponseWriter, r *http.Request) {
	csvPath := s.sampleCSV
	if csvPath == "" {
		csvPath = filepath.Join("recon", "courses-all.csv")
	}
	rows, err := jwxt.ImportReconCSV(csvPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取样本课程失败"})
		return
	}
	courses := toStoreCourses(rows)
	now := s.clk.NowUnixMs()
	if err := s.store.ReplaceGlobalCourses(r.Context(), courses, now); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "导入样本课程失败"})
		return
	}
	s.markCatalogSynced(r.Context(), now)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(courses), "syncedAt": now})
}

func (s *Server) handleConflicts(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []schedule.Item `json:"items"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	if len(body.Items) > 200 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "课程数量超过上限"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conflicts": schedule.DetectConflicts(body.Items)})
}

func (s *Server) handleTimetable(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	u, _ := auth.UserFromContext(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	acc, err := s.store.GetJwxtAccount(ctx, u.ID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && acc.SessionCookieCiphertext == "") {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "请先连接教务系统"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "无法读取教务连接"})
		return
	}
	cookie, err := s.vault.Decrypt(acc.SessionCookieCiphertext)
	if err != nil || cookie == "" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "请重新连接教务系统"})
		return
	}
	courses, err := s.jwxt.Timetable(ctx, cookie)
	if err != nil {
		status := http.StatusBadGateway
		msg := "教务课表暂时不可用，请稍后刷新"
		switch {
		case errors.Is(err, jwxt.ErrSession):
			status = http.StatusConflict
			msg = "教务会话已失效，请重新连接"
		case errors.Is(err, jwxt.ErrNoRound):
			msg = "当前批次未开放，暂时无法读取已选课表"
		case ctx.Err() != nil:
			status = http.StatusGatewayTimeout
			msg = "同步课表超时，请稍后刷新"
		}
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"courses": courses, "syncedAt": s.clk.NowUnixMs()})
}
