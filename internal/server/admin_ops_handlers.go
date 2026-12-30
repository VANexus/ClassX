package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"socl-x/internal/auth"
	"socl-x/internal/reputation"
	"socl-x/internal/store"
)

func (s *Server) recordAdminAudit(ctx context.Context, admin *store.User, module, action, targetID, targetLabel, reason, summary string) {
	if admin == nil {
		return
	}
	name := admin.DisplayName
	if name == "" {
		name = admin.Username
	}
	_ = s.store.InsertAdminAudit(ctx, store.AdminAuditLog{
		ActorID:     admin.ID,
		ActorName:   name,
		Module:      module,
		Action:      action,
		TargetID:    targetID,
		TargetLabel: targetLabel,
		Reason:      strings.TrimSpace(reason),
		Summary:     summary,
		CreatedAt:   s.clk.NowUnixMs(),
	})
}

func (s *Server) requireWritable(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UserFromContext(r.Context())
		if u != nil && u.Role == "admin" {
			next(w, r)
			return
		}
		if gs, err := s.store.GetGlobalSettings(r.Context()); err == nil && gs != nil && gs.MaintenanceMode {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"error":       "系统维护中，当前为只读模式，暂不可提交更改",
				"maintenance": true,
			})
			return
		}
		next(w, r)
	}
}

func (s *Server) effectiveInviteRequired(gs *store.GlobalSettings) bool {
	if gs != nil && gs.InviteRequired != nil {
		return *gs.InviteRequired
	}
	return s.authSvc.DefaultInviteRequired()
}

func (s *Server) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	t0 := time.Now()
	pgOK := s.store.Ping(ctx) == nil
	pgMs := time.Since(t0).Milliseconds()

	t1 := time.Now()
	redisOK := s.bus != nil && s.bus.Ping(ctx) == nil
	redisMs := time.Since(t1).Milliseconds()

	t2 := time.Now()
	engineOK := false
	if s.engine != nil {
		if h, err := s.engine.Health(ctx); err == nil && h.OK {
			engineOK = true
		}
	}
	engineMs := time.Since(t2).Milliseconds()

	t3 := time.Now()
	mongoOK := s.archive != nil && s.archive.Ping(ctx) == nil
	mongoMs := time.Since(t3).Milliseconds()

	stats, _ := s.store.GetAdminOverviewStats(ctx)
	gs, _ := s.store.GetGlobalSettings(ctx)
	if gs != nil {
		gs.EffectiveInviteRequired = s.effectiveInviteRequired(gs)
	}

	var repStats any
	if s.rep != nil {
		courses, _ := s.store.ListGlobalCourses(ctx)
		gap := s.rep.AdminCatalogGapReport(courses)
		lst := s.rep.AdminSearch(reputation.AdminQuery{Page: 1, PageSize: 1})
		repStats = map[string]any{
			"vault":    lst.Stats,
			"degraded": s.rep.Degraded(),
			"coverage": map[string]any{
				"totalCourses":   gap.TotalCourses,
				"matchedExact":   gap.MatchedExact,
				"matchedTeacher": gap.MatchedTeacher,
				"matchedCourse":  gap.MatchedCourse,
				"unmatchedCount": gap.UnmatchedCount,
				"lowSampleCount": gap.LowSampleCount,
				"coveragePct":    gap.CoveragePct,
			},
		}
	}

	var curStats any
	if s.curriculum != nil {
		if ov, err := s.curriculum.AdminOverview(ctx); err == nil {
			curStats = ov.Stats
		}
	}

	audits, _, _ := s.store.ListAdminAudit(ctx, store.AdminAuditFilter{Limit: 10})
	writeJSON(w, http.StatusOK, map[string]any{
		"stats":      stats,
		"settings":   gs,
		"reputation": repStats,
		"curriculum": curStats,
		"audits":     audits,
		"health": map[string]any{
			"ok":         pgOK && redisOK && engineOK,
			"postgres":   boolStatus(pgOK),
			"postgresMs": pgMs,
			"redis":      boolStatus(redisOK),
			"redisMs":    redisMs,
			"engine":     boolStatus(engineOK),
			"engineMs":   engineMs,
			"mongo":      map[bool]string{true: "ok", false: "degraded"}[mongoOK],
			"mongoMs":    mongoMs,
		},
	})
}

func (s *Server) handleAdminListJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	items, total, err := s.store.ListAllJobsForAdmin(r.Context(), store.AdminJobFilter{
		Status:          strings.TrimSpace(q.Get("status")),
		Mode:            strings.TrimSpace(q.Get("mode")),
		Username:        strings.TrimSpace(q.Get("q")),
		IncludeArchived: q.Get("includeArchived") == "true" || q.Get("includeArchived") == "1",
		Limit:           limit,
		Offset:          offset,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取全局任务失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": items, "total": total})
}

func (s *Server) handleAdminGetJob(w http.ResponseWriter, r *http.Request) {
	job, attempts, events, err := s.store.GetJobForAdmin(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "任务不存在"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取任务详情失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"job":      job,
		"attempts": attempts,
		"events":   events,
	})
}

func (s *Server) handleAdminForceCancelJob(w http.ResponseWriter, r *http.Request) {
	admin, _ := auth.UserFromContext(r.Context())
	var body struct {
		Reason string `json:"reason"`
	}
	_ = decodeJSON(w, r, &body)
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写强停/取消原因"})
		return
	}
	jobID := r.PathValue("id")
	userID, prev, err := s.store.AdminForceCancelJob(r.Context(), jobID, "管理员强停："+reason, s.clk.NowUnixMs())
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "任务不存在"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "当前状态不支持取消"})
		return
	}
	if s.oms != nil && userID != "" {
		s.oms.AbortActiveJobs(r.Context(), userID, []string{jobID}, "管理员强停："+reason)
	}
	s.recordAdminAudit(r.Context(), admin, "jobs", "force_cancel", jobID, jobID, reason, fmt.Sprintf("原状态=%s", prev))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "prevStatus": prev})
}

func (s *Server) handleAdminDisarmAllJobs(w http.ResponseWriter, r *http.Request) {
	admin, _ := auth.UserFromContext(r.Context())
	var body struct {
		Reason string `json:"reason"`
	}
	_ = decodeJSON(w, r, &body)
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写批量撤防原因"})
		return
	}
	affected, preflightIDs, err := s.store.AdminDisarmGlobalArmedJobs(r.Context(), "管理员批量撤防："+reason, s.clk.NowUnixMs())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "批量撤防失败"})
		return
	}
	if len(preflightIDs) > 0 && s.oms != nil {
		s.oms.CancelPreflightIDs(r.Context(), preflightIDs, "管理员批量撤防："+reason)
	}
	s.recordAdminAudit(r.Context(), admin, "jobs", "disarm_all", "global", "全部武装任务", reason, fmt.Sprintf("撤防=%d, 取消预检=%d", affected, len(preflightIDs)))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "disarmed": affected, "cancelledPreflight": len(preflightIDs)})
}

func (s *Server) handleAdminSetUserRole(w http.ResponseWriter, r *http.Request) {
	admin, _ := auth.UserFromContext(r.Context())
	targetID := r.PathValue("id")
	var body struct {
		Role   string `json:"role"`
		Reason string `json:"reason"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	if body.Role != "admin" && body.Role != "user" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的角色"})
		return
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写角色变更原因"})
		return
	}
	target, err := s.store.GetUserByID(r.Context(), targetID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	if target.ID == admin.ID && body.Role != "admin" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "不能降级自己的管理员权限"})
		return
	}
	if s.authSvc.IsBootstrapAdmin(target.Username) && body.Role != "admin" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "环境变量主管理员受保护，不可降级"})
		return
	}
	if err := s.store.SetUserRole(r.Context(), targetID, body.Role, s.clk.NowUnixMs()); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.recordAdminAudit(r.Context(), admin, "users", "set_role", target.ID, target.Username, reason, fmt.Sprintf("%s -> %s", target.Role, body.Role))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "role": body.Role})
}

func (s *Server) handleAdminGetUserDetail(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	u, err := s.store.GetUserByID(r.Context(), targetID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	var jwxtStatus, jwxtErr string
	var lastVerifiedAt int64
	if acc, err := s.store.GetJwxtAccount(r.Context(), targetID); err == nil && acc != nil {
		jwxtStatus = acc.Status
		jwxtErr = acc.LastError
		lastVerifiedAt = acc.LastVerifiedAt
	} else {
		jwxtStatus = store.JwxtDisconnected
	}
	prefs, _ := s.store.GetAcademicPrefs(r.Context(), targetID)
	jobs, _ := s.store.ListJobsByUser(r.Context(), targetID, true)
	var binding any
	if s.curriculum != nil {
		binding = s.curriculum.GetUserBindingSummary(r.Context(), targetID)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":             u,
		"isBootstrapAdmin": s.authSvc.IsBootstrapAdmin(u.Username),
		"jwxtStatus":       jwxtStatus,
		"jwxtLastError":    jwxtErr,
		"lastVerifiedAt":   lastVerifiedAt,
		"prefs":            prefs,
		"binding":          binding,
		"jobs":             jobs,
	})
}

func (s *Server) handleAdminCancelUserJobs(w http.ResponseWriter, r *http.Request) {
	admin, _ := auth.UserFromContext(r.Context())
	targetID := r.PathValue("id")
	var body struct {
		Reason string `json:"reason"`
	}
	_ = decodeJSON(w, r, &body)
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写取消原因"})
		return
	}
	target, err := s.store.GetUserByID(r.Context(), targetID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	jobs, err := s.store.ListJobsByUser(r.Context(), targetID, false)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取用户任务失败"})
		return
	}
	var cancelled []string
	for _, j := range jobs {
		if j.Status == store.JobArmed || j.Status == store.JobRunningPreflight || j.Status == store.JobRunningDispatched {
			if _, e := s.store.CancelJob(r.Context(), targetID, j.ID, "管理员强停："+reason, s.clk.NowUnixMs()); e == nil {
				cancelled = append(cancelled, j.ID)
			}
		}
	}
	if len(cancelled) > 0 && s.oms != nil {
		s.oms.AbortActiveJobs(r.Context(), targetID, cancelled, "管理员强停："+reason)
	}
	s.recordAdminAudit(r.Context(), admin, "users", "cancel_user_jobs", target.ID, target.Username, reason, fmt.Sprintf("取消任务数=%d", len(cancelled)))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cancelled": len(cancelled)})
}

func (s *Server) handleAdminClearUserCooldown(w http.ResponseWriter, r *http.Request) {
	admin, _ := auth.UserFromContext(r.Context())
	targetID := r.PathValue("id")
	target, err := s.store.GetUserByID(r.Context(), targetID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	if s.curriculum != nil {
		_ = s.curriculum.AdminClearUserCooldown(r.Context(), targetID)
	}
	s.recordAdminAudit(r.Context(), admin, "curriculum", "clear_cooldown", target.ID, target.Username, "管理员手动解除冷却", "已清除刷新冷却键")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminCurriculumOverview(w http.ResponseWriter, r *http.Request) {
	if s.curriculum == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "培养方案缓存服务暂不可用"})
		return
	}
	ov, err := s.curriculum.AdminOverview(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取培养方案缓存统计失败"})
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

func (s *Server) handleAdminInvalidateTemplate(w http.ResponseWriter, r *http.Request) {
	admin, _ := auth.UserFromContext(r.Context())
	if s.curriculum == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "培养方案缓存服务暂不可用"})
		return
	}
	templateID := r.PathValue("id")
	reason := strings.TrimSpace(r.URL.Query().Get("reason"))
	if reason == "" {
		var body struct {
			Reason string `json:"reason"`
		}
		_ = decodeJSON(w, r, &body)
		reason = strings.TrimSpace(body.Reason)
	}
	if reason == "" {
		reason = "管理员手动失效模板缓存"
	}
	removed, err := s.curriculum.AdminInvalidateTemplate(r.Context(), templateID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "失效模板失败"})
		return
	}
	s.recordAdminAudit(r.Context(), admin, "curriculum", "invalidate_template", templateID, templateID, reason, fmt.Sprintf("解绑用户数=%d", removed))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "unboundUsers": removed})
}

func (s *Server) handleAdminReputationGaps(w http.ResponseWriter, r *http.Request) {
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	courses, err := s.store.ListGlobalCourses(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取课程目录失败"})
		return
	}
	writeJSON(w, http.StatusOK, s.rep.AdminCatalogGapReport(courses))
}

func (s *Server) handleAdminBatchReputation(w http.ResponseWriter, r *http.Request) {
	admin, _ := auth.UserFromContext(r.Context())
	if s.rep == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "口碑库暂不可用"})
		return
	}
	var body struct {
		IDs    []string `json:"ids"`
		Action string   `json:"action"`
		Tier   string   `json:"tier"`
		Reason string   `json:"reason"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写批量操作原因"})
		return
	}
	updated, err := s.rep.AdminBatchMutate(r.Context(), body.IDs, body.Action, body.Tier, repActor(r))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.recordAdminAudit(r.Context(), admin, "reputation", "batch_"+body.Action, "", fmt.Sprintf("%d条记录", updated), reason, fmt.Sprintf("action=%s, tier=%s, updated=%d", body.Action, body.Tier, updated))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": updated})
}

func (s *Server) handleAdminListAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	logs, total, err := s.store.ListAdminAudit(r.Context(), store.AdminAuditFilter{
		Module: strings.TrimSpace(q.Get("module")),
		Actor:  strings.TrimSpace(q.Get("actor")),
		Query:  strings.TrimSpace(q.Get("q")),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取审计日志失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs, "total": total})
}
