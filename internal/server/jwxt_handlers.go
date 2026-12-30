package server

import (
	"errors"
	"net/http"
	"time"

	"socl-x/internal/auth"
	"socl-x/internal/store"
)

func (s *Server) handleJwxtLogin(w http.ResponseWriter, r *http.Request) {
	if !s.checkRate(w, r, "jwxt_bind", 20, time.Minute) {
		return
	}
	u, _ := auth.UserFromContext(r.Context())
	var body struct {
		StudentNo   string `json:"studentNo"`
		Password    string `json:"password"`
		Captcha     string `json:"captcha"`
		AutoCaptcha bool   `json:"autoCaptcha"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	cookie, attempts, err := s.resolveLoginCookie(r, body.StudentNo, body.Password, body.Captcha, body.AutoCaptcha)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	now := s.clk.NowUnixMs()
	if err := s.authSvc.BindVerifiedCookie(r.Context(), s.portal, u, body.StudentNo, cookie, body.Password, now); err != nil {
		writeAuthError(w, err)
		return
	}
	_, _ = s.bus.PublishUserEvent(r.Context(), u.ID, "session_heartbeat", map[string]any{
		"status":     store.JwxtActive,
		"verifiedAt": now,
		"relogin":    true,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"status":          store.JwxtActive,
		"verifiedAt":      now,
		"autoCaptcha":     attempts > 0,
		"captchaAttempts": attempts,
	})
}

func (s *Server) handleJwxtImportSession(w http.ResponseWriter, r *http.Request) {
	if !s.checkRate(w, r, "jwxt_bind", 20, time.Minute) {
		return
	}
	u, _ := auth.UserFromContext(r.Context())
	var body struct {
		StudentNo  string `json:"studentNo"`
		JSESSIONID string `json:"jsessionid"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	now := s.clk.NowUnixMs()
	// Always verify identity against the portal; never allow skipVerify or overwriting active credentials with invalid cookies.
	if err := s.authSvc.BindVerifiedCookie(r.Context(), s.portal, u, body.StudentNo, body.JSESSIONID, "", now); err != nil {
		writeAuthError(w, err)
		return
	}
	_, _ = s.bus.PublishUserEvent(r.Context(), u.ID, "session_heartbeat", map[string]any{
		"status":     store.JwxtActive,
		"verifiedAt": now,
		"relogin":    true,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": store.JwxtActive, "verifiedAt": now})
}

func (s *Server) handleJwxtStatus(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	acc, err := s.store.GetJwxtAccount(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"userId":         u.ID,
			"studentNo":      u.Username,
			"status":         store.JwxtDisconnected,
			"lastVerifiedAt": 0,
			"lastError":      "",
		})
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

func (s *Server) handleJwxtCheck(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	acc, err := s.store.GetJwxtAccount(r.Context(), u.ID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "尚未绑定教务账号"})
		return
	}
	cookie, err := s.vault.Decrypt(acc.SessionCookieCiphertext)
	if err != nil || cookie == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无有效会话"})
		return
	}
	vErr := s.portal.VerifySession(r.Context(), cookie)
	if vErr != nil && !errors.Is(vErr, auth.ErrPortalSession) {
		// Transient portal outage is not evidence that the session expired.
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "教务暂时不可达，请稍后重试"})
		return
	}
	now := s.clk.NowUnixMs()
	status := store.JwxtActive
	msg := ""
	if vErr != nil {
		status = store.JwxtExpired
		msg = "教务会话已失效"
	}
	_, _ = s.store.SaveSessionCheck(r.Context(), *acc, acc.SessionCookieCiphertext, status, msg, now)
	if status != store.JwxtActive {
		_, _ = s.bus.PublishUserEvent(r.Context(), u.ID, "session_expired", map[string]any{"status": status, "message": msg})
	} else {
		_, _ = s.bus.PublishUserEvent(r.Context(), u.ID, "session_heartbeat", map[string]any{"status": status, "verifiedAt": now})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": vErr == nil, "status": status, "message": msg, "verifiedAt": now})
}
