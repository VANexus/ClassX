package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"socl-x/internal/auth"
	"socl-x/internal/store"
)

func (s *Server) handleGetPublicSettings(w http.ResponseWriter, r *http.Request) {
	gs, err := s.store.GetGlobalSettings(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "无法读取全局设置"})
		return
	}
	writeJSON(w, http.StatusOK, gs)
}

func (s *Server) handleUpdateGlobalSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SelectionTerm       *string `json:"selectionTerm"`
		RoundNumber         *int    `json:"roundNumber"`
		AutoNext            *bool   `json:"autoNext"`
		FireMode            *string `json:"fireMode"`
		FireAt              *int64  `json:"fireAt"`
		LeadMs              *int64  `json:"leadMs"`
		WaveIntervalMs      *uint64 `json:"waveIntervalMs"`
		MaxWaves            *int    `json:"maxWaves"`
		MaxConcurrentGroups *int    `json:"maxConcurrentGroups"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}

	cur, err := s.store.GetGlobalSettings(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "无法读取全局设置"})
		return
	}
	if body.SelectionTerm != nil && strings.TrimSpace(*body.SelectionTerm) != "" {
		cur.SelectionTerm = strings.TrimSpace(*body.SelectionTerm)
	}
	if body.FireMode != nil {
		if *body.FireMode != "auto" && *body.FireMode != "manual" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的时间来源"})
			return
		}
		if cur.FireMode != *body.FireMode && *body.FireMode == "auto" {
			cur.FireAt = 0
			cur.RoundCheckedAt = 0
			cur.RoundSyncError = ""
		}
		cur.FireMode = *body.FireMode
	}
	if body.RoundNumber != nil {
		if *body.RoundNumber < 2 || *body.RoundNumber > 5 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "支持第二至第五轮"})
			return
		}
		if cur.FireMode == "auto" && cur.RoundNumber != *body.RoundNumber {
			cur.FireAt = 0
			cur.RoundCheckedAt = 0
			cur.RoundSyncError = ""
		}
		cur.RoundNumber = *body.RoundNumber
	}
	// Always honor autoNext even when roundNumber is omitted.
	if body.AutoNext != nil {
		nextVal := *body.AutoNext && cur.FireMode == "auto"
		if cur.AutoNext != nextVal {
			cur.FireAt = 0
			cur.RoundCheckedAt = 0
			cur.RoundSyncError = ""
		}
		cur.AutoNext = nextVal
	}
	if cur.FireMode == "manual" {
		if body.FireAt != nil {
			if *body.FireAt <= s.clk.NowUnixMs() {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写未来的手动开抢时间"})
				return
			}
			cur.FireAt = *body.FireAt
			cur.RoundCheckedAt = 0
			cur.RoundSyncError = ""
		}
		cur.AutoNext = false
	}
	if body.LeadMs != nil {
		if *body.LeadMs < -500 || *body.LeadMs > 500 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "提前量需在 -500..500 ms 之间"})
			return
		}
		cur.LeadMs = *body.LeadMs
	}
	if body.WaveIntervalMs != nil {
		if *body.WaveIntervalMs < 10 || *body.WaveIntervalMs > 5000 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "波次间隔需在 10..5000 ms 之间"})
			return
		}
		cur.WaveIntervalMs = *body.WaveIntervalMs
	}
	if body.MaxWaves != nil {
		if *body.MaxWaves < 1 || *body.MaxWaves > 50 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "波次上限需在 1..50 之间"})
			return
		}
		cur.MaxWaves = *body.MaxWaves
	}
	if body.MaxConcurrentGroups != nil {
		if *body.MaxConcurrentGroups < 1 || *body.MaxConcurrentGroups > 8 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "并发组数需在 1..8 之间"})
			return
		}
		cur.MaxConcurrentGroups = *body.MaxConcurrentGroups
	}

	preflightCancel, err := s.store.SaveGlobalSettings(r.Context(), *cur, s.clk.NowUnixMs())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无法保存全局设置"})
		return
	}
	if len(preflightCancel) > 0 && s.oms != nil {
		s.oms.CancelPreflightIDs(r.Context(), preflightCancel, "全局开抢时间或轮次已变更")
	}
	if cur.FireMode == "auto" {
		s.refreshRound(r.Context(), true)
		if latest, e := s.store.GetGlobalSettings(r.Context()); e == nil {
			cur = latest
		}
	}
	writeJSON(w, http.StatusOK, cur)
}

func (s *Server) handleListInvites(w http.ResponseWriter, r *http.Request) {
	invites, err := s.store.ListInviteCodes(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取邀请码失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": invites})
}

func (s *Server) handleCreateInvite(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	var body struct {
		Code           string `json:"code"`
		MaxUses        int    `json:"maxUses"`
		ExpiresInHours int    `json:"expiresInHours"`
		Note           string `json:"note"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	code := strings.ToUpper(strings.TrimSpace(body.Code))
	if code == "" {
		raw, err := auth.RandomToken(6)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "生成邀请码失败"})
			return
		}
		code = strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(raw, "-", "X"), "_", "Y"))
	}
	now := s.clk.NowUnixMs()
	var expiresAt int64
	if body.ExpiresInHours > 0 {
		expiresAt = now + int64((time.Duration(body.ExpiresInHours)*time.Hour)/time.Millisecond)
	}
	ic := store.InviteCode{
		Code:      code,
		MaxUses:   max(0, body.MaxUses),
		UsedCount: 0,
		ExpiresAt: expiresAt,
		Note:      strings.TrimSpace(body.Note),
		CreatedBy: u.Username,
		CreatedAt: now,
	}
	if err := s.store.CreateInviteCode(r.Context(), ic); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "邀请码已存在"})
			return
		}
		writeJSON(w, http.StatusConflict, map[string]string{"error": "邀请码已存在或保存失败"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"invite": ic})
}

func (s *Server) handleDeleteInvite(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteInviteCode(r.Context(), r.PathValue("code")); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "删除邀请码失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsersForAdmin(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取用户列表失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) handleKickUser(w http.ResponseWriter, r *http.Request) {
	admin, _ := auth.UserFromContext(r.Context())
	targetID := r.PathValue("id")
	if targetID == admin.ID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "不能踢出自己"})
		return
	}
	cancelled, err := s.store.KickUser(r.Context(), targetID, s.clk.NowUnixMs())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "操作失败"})
		return
	}
	// Terminate live SSE connections immediately via Redis PubSub.
	if s.bus != nil {
		_ = s.bus.PublishKick(r.Context(), targetID)
	}
	if len(cancelled) > 0 && s.oms != nil {
		s.oms.AbortActiveJobs(r.Context(), targetID, cancelled, "账号已禁用")
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cancelledJobs": len(cancelled)})
}

func (s *Server) handleUnbanUser(w http.ResponseWriter, r *http.Request) {
	if err := s.store.UnbanUser(r.Context(), r.PathValue("id")); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "操作失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
