package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"socl-x/internal/auth"
)

func (s *Server) handleEngineHealth(w http.ResponseWriter, r *http.Request) {
	if s.engine == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "engine not configured"})
		return
	}
	h, err := s.engine.Health(r.Context())
	if err != nil || !h.OK {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "engine unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, h)
}

func (s *Server) handleCalibrate(w http.ResponseWriter, r *http.Request) {
	if !s.checkRate(w, r, "calibrate", 10, time.Minute) {
		return
	}
	var body struct {
		TargetURL string `json:"targetUrl"`
		Samples   int    `json:"samples"`
	}
	_ = decodeJSON(w, r, &body)
	if body.TargetURL != "" && body.TargetURL != s.jwxt.BaseURL {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "仅允许校准已配置的教务地址"})
		return
	}
	samples := body.Samples
	if samples <= 0 {
		samples = 22
	}
	if samples > 32 {
		samples = 32
	}
	res, err := s.engine.Calibrate(r.Context(), s.jwxt.BaseURL, samples)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "教务校时失败，请稍后重试"})
		return
	}
	u, _ := auth.UserFromContext(r.Context())
	if s.bus != nil {
		_, _ = s.bus.PublishUserEvent(r.Context(), u.ID, "clock_sample", res)
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	u, _ := auth.UserFromContext(r.Context())
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	lastID := r.Header.Get("Last-Event-ID")
	if lastID == "" {
		lastID = r.URL.Query().Get("lastEventId")
	}

	ch, unsub, err := s.bus.SubscribeUserStream(r.Context(), u.ID, lastID)
	if err != nil {
		http.Error(w, "stream unavailable", http.StatusServiceUnavailable)
		return
	}
	defer unsub()

	_, _ = fmt.Fprintf(w, "data: {\"type\":\"connected\",\"atUnixMs\":%d}\n\n", s.clk.NowUnixMs())
	flusher.Flush()

	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case evt, open := <-ch:
			if !open {
				return
			}
			b, err := json.Marshal(evt)
			if err != nil {
				continue
			}
			if evt.ID != "" {
				_, _ = fmt.Fprintf(w, "id: %s\ndata: %s\n\n", evt.ID, b)
			} else {
				_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			}
			flusher.Flush()
		case <-keepAlive.C:
			_, _ = fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}
