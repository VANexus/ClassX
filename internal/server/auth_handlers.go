package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"socl-x/internal/auth"
)

const captchaNonceCookie = "socl_captcha_nonce"

func (s *Server) handlePublicCaptcha(w http.ResponseWriter, r *http.Request) {
	if !s.checkRate(w, r, "captcha", 30, time.Minute) {
		return
	}
	tempSess, img, ct, err := s.portal.FetchCaptcha(r.Context())
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "无法拉取教务验证码"})
		return
	}
	nonce, err := auth.RandomToken(24)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "验证码会话初始化失败"})
		return
	}
	if err := s.bus.StoreCaptchaSession(r.Context(), nonce, tempSess, 5*time.Minute); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "验证码会话存储不可用"})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     captchaNonceCookie,
		Value:    nonce,
		Path:     s.authSvc.CookiePath(),
		HttpOnly: true,
		Secure:   s.authSvc.CookieSecure(),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   300,
	})
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(img)
}

func (s *Server) consumeCaptchaCookie(r *http.Request) string {
	c, err := r.Cookie(captchaNonceCookie)
	if err != nil || c.Value == "" {
		return ""
	}
	sess, err := s.bus.ConsumeCaptchaSession(r.Context(), c.Value)
	if err != nil {
		return ""
	}
	return sess
}

func (s *Server) resolveLoginCookie(r *http.Request, studentNo, password, captcha string, autoCaptcha bool) (cookie string, attempts int, err error) {
	if autoCaptcha && strings.TrimSpace(captcha) == "" {
		return s.portal.AutoLogin(r.Context(), strings.TrimSpace(studentNo), password, 6)
	}
	if strings.TrimSpace(captcha) == "" {
		return "", 0, errors.New("请输入验证码")
	}
	tempSess := s.consumeCaptchaCookie(r)
	if tempSess == "" {
		return "", 0, errors.New("验证码已过期，请刷新重试")
	}
	ck, err := s.portal.Login(r.Context(), tempSess, strings.TrimSpace(studentNo), password, strings.TrimSpace(captcha))
	return ck, 0, err
}

func writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrPortalOCRMissing):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
	case errors.Is(err, auth.ErrIdentityMismatch):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
	}
}

func (s *Server) handlePublicJwxtLogin(w http.ResponseWriter, r *http.Request) {
	if !s.checkRate(w, r, "auth_login", 20, time.Minute) {
		return
	}
	var body struct {
		StudentNo   string `json:"studentNo"`
		Password    string `json:"password"`
		Captcha     string `json:"captcha"`
		InviteCode  string `json:"inviteCode"`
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
	u, token, err := s.authSvc.LoginWithVerifiedCookie(
		r.Context(), s.portal, body.StudentNo, cookie, body.Password, body.InviteCode, s.clk.NowUnixMs(),
	)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	s.authSvc.SetSessionCookie(w, token)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":            u,
		"jwxtStatus":      "active",
		"autoCaptcha":     attempts > 0,
		"captchaAttempts": attempts,
	})
}

func (s *Server) handlePublicJwxtSession(w http.ResponseWriter, r *http.Request) {
	if !s.checkRate(w, r, "auth_session", 20, time.Minute) {
		return
	}
	var body struct {
		StudentNo  string `json:"studentNo"`
		JSESSIONID string `json:"jsessionid"`
		InviteCode string `json:"inviteCode"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求格式无效"})
		return
	}
	u, token, err := s.authSvc.LoginWithVerifiedCookie(
		r.Context(), s.portal, body.StudentNo, body.JSESSIONID, "", body.InviteCode, s.clk.NowUnixMs(),
	)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	s.authSvc.SetSessionCookie(w, token)
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "jwxtStatus": "active"})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.SessionCookieName); err == nil {
		s.authSvc.Logout(r.Context(), c.Value)
	}
	s.authSvc.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}
