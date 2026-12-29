package server

import (
	"context"
	"errors"
	"log"
	"time"

	"socl-x/internal/jwxt"
)

// Poll one active session for the shared schedule. A disabled account or
// expired cookie cannot provide a time. No login or course operation is needed.
func (s *Server) RunRoundSync(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		s.refreshRound(ctx, true)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) refreshRound(ctx context.Context, force bool) {
	if !s.roundMu.TryLock() {
		return
	}
	defer s.roundMu.Unlock()
	gs, err := s.store.GetGlobalSettings(ctx)
	if err != nil || gs.FireMode != "auto" {
		return
	}
	if !force && time.Since(time.UnixMilli(gs.RoundCheckedAt)) < 5*time.Minute && gs.RoundSyncError == "" {
		return
	}
	if !force && time.Since(s.lastRoundAttempt) < 30*time.Second {
		return
	}
	s.lastRoundAttempt = time.Now()
	probe, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	number, next := gs.RoundNumber, gs.AutoNext
	// Keep the already published time through the handoff and retry window.
	if gs.FireAt > 0 && time.Until(time.UnixMilli(gs.FireAt)) <= time.Minute && time.Since(time.UnixMilli(gs.FireAt)) < 3*time.Minute {
		return
	}
	detected, start, err := s.readRound(probe, number, next)
	if ctx.Err() != nil {
		return
	}
	// Catalog refreshes and admin edits can finish while the request is in flight.
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	gs, readErr := s.store.GetGlobalSettings(ctx)
	if readErr != nil || gs.FireMode != "auto" || gs.RoundNumber != number || gs.AutoNext != next {
		return
	}
	if err == nil {
		if detected != 0 && detected != number {
			gs.RoundNumber = detected
		}
		gs.FireAt = start
		gs.RoundCheckedAt = time.Now().UnixMilli()
		gs.RoundSyncError = ""
	} else if errors.Is(err, jwxt.ErrSession) {
		gs.RoundSyncError = "暂无有效教务会话，登录教务后自动重试"
	} else {
		gs.RoundSyncError = "暂时无法核实教务批次，将自动重试"
	}
	if e := s.store.SaveGlobalSettings(ctx, *gs); e != nil && ctx.Err() == nil {
		log.Print("保存全局设置失败")
	}
}

func (s *Server) readRound(ctx context.Context, number int, next bool) (int, int64, error) {
	sessions, err := s.store.RoundSessions(ctx)
	if err != nil {
		return 0, 0, err
	}
	for _, cipher := range sessions {
		cookie, err := s.vault.Decrypt(cipher)
		if err != nil || cookie == "" {
			continue
		}
		detected, start, err := s.jwxt.PublishedRound(ctx, cookie, number, next, time.Now())
		if !errors.Is(err, jwxt.ErrSession) {
			return detected, start, err
		}
	}
	return 0, 0, jwxt.ErrSession
}

func (s *Server) markCatalogSynced(ctx context.Context, now int64) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	if gs, err := s.store.GetGlobalSettings(ctx); err == nil {
		gs.CatalogSyncedAt = now
		if e := s.store.SaveGlobalSettings(ctx, *gs); e != nil && ctx.Err() == nil {
			log.Print("保存全局设置失败")
		}
	}
}
