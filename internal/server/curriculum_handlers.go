package server

import (
	"errors"
	"net/http"
	"time"

	"socl-x/internal/auth"
	"socl-x/internal/curriculum"
	"socl-x/internal/jwxt"
	"socl-x/internal/recommender"
	"socl-x/internal/store"
)

func (s *Server) SetCurriculum(svc *curriculum.Service) {
	s.curriculum = svc
}

func (s *Server) loadUserPlanContext(r *http.Request) (userID, studentNo, cookie, term string, enrolled []jwxt.EnrolledCourse, catalog []store.Course, prefs *store.AcademicPrefs) {
	u, _ := auth.UserFromContext(r.Context())
	if u == nil {
		return
	}
	userID = u.ID
	studentNo = u.Username
	if acc, err := s.store.GetJwxtAccount(r.Context(), u.ID); err == nil && acc != nil {
		if acc.StudentNo != "" {
			studentNo = acc.StudentNo
		}
		if ck, err := s.vault.Decrypt(acc.SessionCookieCiphertext); err == nil {
			cookie = ck
		}
	}
	term = jwxt.SelectionTerm
	if gs, err := s.store.GetGlobalSettings(r.Context()); err == nil && gs != nil && gs.SelectionTerm != "" {
		term = gs.SelectionTerm
	}
	catalog, _ = s.store.ListGlobalCourses(r.Context())
	prefs, _ = s.store.GetAcademicPrefs(r.Context(), u.ID)
	if cookie != "" {
		if rows, err := s.jwxt.Timetable(r.Context(), cookie); err == nil {
			enrolled = rows
		}
	}
	return
}

func (s *Server) handleGetPlan(w http.ResponseWriter, r *http.Request) {
	if s.curriculum == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "培养方案服务暂不可用", "degraded": true})
		return
	}
	allowFetch := r.URL.Query().Get("cacheOnly") != "1"
	userID, studentNo, cookie, term, enrolled, catalog, prefs := s.loadUserPlanContext(r)
	diag, err := s.curriculum.GetDiagnostic(
		r.Context(), userID, studentNo, cookie, term, enrolled, catalog, prefs, allowFetch, false, s.clk.NowUnixMs(),
	)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"diagnostic": diag,
		"prefs":      defaultPrefs(userID, prefs, diag),
	})
}

func (s *Server) handleSyncPlan(w http.ResponseWriter, r *http.Request) {
	if s.curriculum == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "培养方案服务暂不可用"})
		return
	}
	userID, studentNo, cookie, term, enrolled, catalog, prefs := s.loadUserPlanContext(r)
	if cookie == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请先连接教务系统后再同步培养方案"})
		return
	}
	cooldown := curriculum.RefreshCooldown
	if gs, err := s.store.GetGlobalSettings(r.Context()); err == nil && gs != nil && gs.CurriculumCooldownMin > 0 {
		cooldown = time.Duration(gs.CurriculumCooldownMin) * time.Minute
	}
	diag, err := s.curriculum.GetDiagnosticWithCooldown(
		r.Context(), userID, studentNo, cookie, term, enrolled, catalog, prefs, true, true, cooldown, s.clk.NowUnixMs(),
	)
	if err != nil {
		var cdErr curriculum.CooldownError
		if errors.As(err, &cdErr) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"error":             cdErr.Error(),
				"retryAfterSeconds": cdErr.RetryAfterSeconds,
			})
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"diagnostic": diag,
		"prefs":      defaultPrefs(userID, prefs, diag),
	})
}

func (s *Server) handleSavePlanPrefs(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	var body store.AcademicPrefs
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	body.UserID = u.ID
	if body.CurrentSemester < 0 || body.CurrentSemester > 8 {
		body.CurrentSemester = 0
	}
	if body.TargetCredits < 1 || body.TargetCredits > 20 {
		body.TargetCredits = 6
	}
	switch body.Strategy {
	case recommender.StrategyGapFirst, recommender.StrategyReputationFirst, recommender.StrategyCompactNoMorning:
	default:
		body.Strategy = recommender.StrategyGapFirst
	}
	body.UpdatedAt = s.clk.NowUnixMs()
	if err := s.store.UpsertAcademicPrefs(r.Context(), body); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存偏好失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "prefs": body})
}

func (s *Server) handleRecommendations(w http.ResponseWriter, r *http.Request) {
	var req recommender.Request
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	userID, studentNo, cookie, term, enrolled, catalog, prefs := s.loadUserPlanContext(r)
	var diag *curriculum.Diagnostic
	if s.curriculum != nil {
		diag, _ = s.curriculum.GetDiagnostic(
			r.Context(), userID, studentNo, cookie, term, enrolled, catalog, prefs, false, false, s.clk.NowUnixMs(),
		)
	}
	if req.Campus == "" && diag != nil && diag.ActiveCampus != "" {
		req.Campus = diag.ActiveCampus
	}
	plans := recommender.Generate(req, catalog, enrolled, diag, s.rep)
	writeJSON(w, http.StatusOK, map[string]any{
		"plans":     plans,
		"hasPlan":   diag != nil && diag.HasPlan,
		"usedCampus": req.Campus,
	})
}

func defaultPrefs(userID string, prefs *store.AcademicPrefs, diag *curriculum.Diagnostic) store.AcademicPrefs {
	if prefs != nil {
		return *prefs
	}
	p := store.AcademicPrefs{
		UserID:         userID,
		TargetCredits:  6,
		NoEarlyMorning: true,
		AvoidBlack:     true,
		PreferCompact:  true,
		Strategy:       recommender.StrategyGapFirst,
	}
	if diag != nil {
		p.CurrentSemester = diag.ActiveSemester
		p.Campus = diag.ActiveCampus
	}
	return p
}
