package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"socl-x/internal/auth"
	"socl-x/internal/jwxt"
	"socl-x/internal/store"
)

func (s *Server) handleTimetable(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	u, _ := auth.UserFromContext(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	acc, err := s.store.GetJwxtAccount(ctx, u.ID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && acc.SessionCookieCiphertext == "") {
		writeJSON(w, 409, map[string]string{"error": "请先连接教务系统"})
		return
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "无法读取教务连接"})
		return
	}
	cookie, err := s.vault.Decrypt(acc.SessionCookieCiphertext)
	if err != nil || cookie == "" {
		writeJSON(w, 409, map[string]string{"error": "请重新连接教务系统"})
		return
	}
	courses, err := s.jwxt.Timetable(ctx, cookie)
	if err != nil {
		status := http.StatusBadGateway
		msg := "教务课表暂时不可用，请稍后刷新"
		switch {
		case errors.Is(err, jwxt.ErrSession):
			status = 409
			msg = "教务会话已失效，请重新连接"
		case errors.Is(err, jwxt.ErrNoRound):
			msg = "当前批次未开放，暂时无法读取已选课表"
		case ctx.Err() != nil:
			status = 504
			msg = "同步课表超时，请稍后刷新"
		}
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}
	writeJSON(w, 200, map[string]any{"courses": courses, "syncedAt": time.Now().UnixMilli()})
}
