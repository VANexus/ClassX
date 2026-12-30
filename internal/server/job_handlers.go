package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"socl-x/internal/auth"
	"socl-x/internal/store"
)

type targetInput struct {
	GroupKey    string `json:"groupKey"`
	Priority    int    `json:"priority"`
	ClassID     string `json:"classId"`
	Endpoint    string `json:"endpoint"`
	CourseName  string `json:"courseName"`
	Teacher     string `json:"teacher"`
	ScheduleRaw string `json:"scheduleRaw"`
}

func validateTargets(jobID string, inputs []targetInput) ([]store.JobTarget, error) {
	if len(inputs) == 0 {
		return nil, errors.New("请至少选择一门课程")
	}
	if len(inputs) > 40 {
		return nil, errors.New("单次任务最多包含 40 个教学班")
	}
	out := make([]store.JobTarget, 0, len(inputs))
	for i, t := range inputs {
		cid := strings.TrimSpace(t.ClassID)
		if cid == "" {
			return nil, errors.New("教学班 ID 不能为空")
		}
		ep := strings.TrimSpace(t.Endpoint)
		if ep == "" {
			ep = "bxxkOper"
		}
		if !allowedEndpoints[ep] {
			return nil, errors.New("不支持的选课入口类型")
		}
		gk := strings.TrimSpace(t.GroupKey)
		if gk == "" {
			gk = strings.TrimSpace(t.CourseName)
		}
		if gk == "" {
			gk = cid
		}
		prio := t.Priority
		if prio <= 0 {
			prio = i + 1
		}
		out = append(out, store.JobTarget{
			ID:          uuid.NewString(),
			JobID:       jobID,
			GroupKey:    gk,
			Priority:    prio,
			ClassID:     cid,
			Endpoint:    ep,
			CourseName:  strings.TrimSpace(t.CourseName),
			Teacher:     strings.TrimSpace(t.Teacher),
			ScheduleRaw: strings.TrimSpace(t.ScheduleRaw),
		})
	}
	return out, nil
}

func clampWatchInterval(ms int) int {
	if ms < 500 {
		return 1500
	}
	if ms > 60000 {
		return 60000
	}
	return ms
}

func normalizeWatchPolicy(p string) string {
	if p == store.WatchContinuous {
		return store.WatchContinuous
	}
	return store.WatchSingleShot
}

func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	includeArchived := r.URL.Query().Get("includeArchived") == "true"
	jobs, err := s.store.ListJobsByUser(r.Context(), u.ID, includeArchived)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取任务列表失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

func (s *Server) handleCreateJob(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	var body struct {
		Name                string        `json:"name"`
		Mode                string        `json:"mode"`
		WatchPolicy         string        `json:"watchPolicy"`
		FallbackOnConflict  bool          `json:"fallbackOnConflict"`
		LeadMs              int64         `json:"leadMs"`
		WaveIntervalMs      uint64        `json:"waveIntervalMs"`
		MaxWaves            int           `json:"maxWaves"`
		MaxConcurrentGroups int           `json:"maxConcurrentGroups"`
		WatchIntervalMs     int           `json:"watchIntervalMs"`
		ArmNow              bool          `json:"armNow"`
		Targets             []targetInput `json:"targets"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	jobID := uuid.NewString()
	targets, err := validateTargets(jobID, body.Targets)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if body.Mode != "watch" {
		body.Mode = "scheduled"
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = "抢课任务 " + s.clk.Now().Format("01-02 15:04")
	}

	nowMs := s.clk.NowUnixMs()
	var fireAt int64
	leadMs := max(-500, min(500, body.LeadMs))
	waveInterval := max(uint64(10), min(uint64(5000), body.WaveIntervalMs))
	if body.WaveIntervalMs == 0 {
		waveInterval = 35
	}
	maxWaves := max(1, min(50, body.MaxWaves))
	if body.MaxWaves == 0 {
		maxWaves = 12
	}
	maxGroups := max(1, min(8, body.MaxConcurrentGroups))
	if body.MaxConcurrentGroups == 0 {
		maxGroups = 2
	}

	if body.Mode == "scheduled" {
		gs, err := s.store.GetGlobalSettings(r.Context())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取开抢时间失败"})
			return
		}
		fireAt = gs.FireAt
		if body.ArmNow && gs.FireAt <= nowMs {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "开抢时间待定或已过，请先保存草稿"})
			return
		}
		leadMs = gs.LeadMs
		waveInterval = gs.WaveIntervalMs
		maxWaves = gs.MaxWaves
		maxGroups = gs.MaxConcurrentGroups
	}

	if body.ArmNow && u.Role != "admin" {
		if gs, e := s.store.GetGlobalSettings(r.Context()); e == nil && gs != nil && gs.MaxArmedJobsPerUser > 0 {
			if cnt, e := s.store.CountActiveArmedJobsByUser(r.Context(), u.ID); e == nil && cnt >= gs.MaxArmedJobsPerUser {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "已达到单用户最大武装任务上限"})
				return
			}
		}
	}
	status := store.JobDraft
	if body.ArmNow {
		status = store.JobArmed
	}
	job := store.Job{
		ID:                  jobID,
		UserID:              u.ID,
		Name:                name,
		Mode:                body.Mode,
		WatchPolicy:         normalizeWatchPolicy(body.WatchPolicy),
		FallbackOnConflict:  body.FallbackOnConflict,
		FireAt:              fireAt,
		LeadMs:              leadMs,
		WaveIntervalMs:      waveInterval,
		MaxWaves:            maxWaves,
		MaxConcurrentGroups: maxGroups,
		WatchIntervalMs:     clampWatchInterval(body.WatchIntervalMs),
		Status:              status,
	}
	if err := s.store.CreateJob(r.Context(), job, targets, nowMs); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "创建任务失败"})
		return
	}
	job.Targets = targets
	writeJSON(w, http.StatusCreated, map[string]any{"job": job})
}

func (s *Server) handleUpdateDraftJob(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	jobID := r.PathValue("id")
	var body struct {
		Name               string        `json:"name"`
		Mode               string        `json:"mode"`
		WatchPolicy        string        `json:"watchPolicy"`
		FallbackOnConflict bool          `json:"fallbackOnConflict"`
		WatchIntervalMs    int           `json:"watchIntervalMs"`
		Targets            []targetInput `json:"targets"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	targets, err := validateTargets(jobID, body.Targets)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if body.Mode != "watch" {
		body.Mode = "scheduled"
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "任务名称不能为空"})
		return
	}
	updated, err := s.store.UpdateDraftJob(
		r.Context(), u.ID, jobID, name, body.Mode,
		normalizeWatchPolicy(body.WatchPolicy), body.FallbackOnConflict,
		clampWatchInterval(body.WatchIntervalMs), targets, s.clk.NowUnixMs(),
	)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "任务不存在"})
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "仅允许编辑尚未派发的草稿任务"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "更新任务失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": updated})
}

func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	job, err := s.store.GetJob(r.Context(), u.ID, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "任务不存在"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": job})
}

func (s *Server) handleArchiveOrDeleteJob(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	action, err := s.store.ArchiveOrDeleteJob(r.Context(), u.ID, r.PathValue("id"), s.clk.NowUnixMs())
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "任务不存在"})
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "运行中或对账中的任务不能删除或归档，请先取消"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "操作失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "action": action})
}

func (s *Server) handleGetJobArchive(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	jobID := r.PathValue("id")
	if _, err := s.store.GetJob(r.Context(), u.ID, jobID); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "任务不存在"})
		return
	}
	if s.archive == nil {
		writeJSON(w, http.StatusOK, map[string]any{"dossier": nil})
		return
	}
	doc, err := s.archive.GetJobDossier(r.Context(), u.ID, jobID)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"dossier": nil, "degraded": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dossier": doc})
}

func (s *Server) handleArmJob(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	if u.Role != "admin" {
		if gs, e := s.store.GetGlobalSettings(r.Context()); e == nil && gs != nil && gs.MaxArmedJobsPerUser > 0 {
			if cnt, e := s.store.CountActiveArmedJobsByUser(r.Context(), u.ID); e == nil && cnt >= gs.MaxArmedJobsPerUser {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "已达到单用户最大武装任务上限"})
				return
			}
		}
	}
	job, err := s.store.GetJob(r.Context(), u.ID, r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "任务不存在"})
		return
	}
	nowMs := s.clk.NowUnixMs()
	var expectedFireAt int64 = job.FireAt
	if job.Mode == "scheduled" {
		if job.FireAt <= nowMs {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "开抢时间待定或已过，无法武装"})
			return
		}
		if job.PersonalRound == 0 {
			gs, e := s.store.GetGlobalSettings(r.Context())
			if e != nil || gs.FireAt != job.FireAt {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "开抢时间已更新，请刷新后再试"})
				return
			}
			expectedFireAt = gs.FireAt
		}
	}
	ok, err := s.store.ArmDraft(r.Context(), u.ID, job.ID, expectedFireAt, nowMs)
	if err != nil || !ok {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "任务已执行或状态已变化，无法再次武装"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": store.JobArmed})
}

func (s *Server) handleDisarmJob(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	ok, err := s.store.DisarmPending(r.Context(), u.ID, r.PathValue("id"), s.clk.NowUnixMs())
	if err != nil || !ok {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "只能撤销尚未执行的已武装任务"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": store.JobDraft})
}

func (s *Server) handleCancelJob(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	if err := s.oms.Cancel(r.Context(), u.ID, r.PathValue("id"), "用户手动取消"); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "任务不存在"})
			return
		}
		writeJSON(w, http.StatusConflict, map[string]string{"error": "当前状态不可取消"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleFireJob(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	if err := s.oms.FireNow(r.Context(), u.ID, r.PathValue("id")); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "status": store.JobRunningPreflight})
}

func (s *Server) handleJobEvents(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	events, err := s.store.JobEvents(r.Context(), u.ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "任务不存在"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取执行记录失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

func (s *Server) handleJobAttempts(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	attempts, err := s.store.ListAttempts(r.Context(), u.ID, r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "任务不存在"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取提交明细失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"attempts": attempts})
}
