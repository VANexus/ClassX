package server

import (
	"context"
	"errors"
	"log"
	"time"

	"socl-x/internal/clock"
	"socl-x/internal/jwxt"
)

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
	if force {
		// Forced admin updates serialize cleanly instead of being dropped by TryLock.
		s.roundMu.Lock()
	} else if !s.roundMu.TryLock() {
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
	s.lastRoundAttempt = s.clk.Now()

	// Evaluate freeze window in campus clock frame, never raw host time.
	frame := clock.CampusFrame{}
	if s.engine != nil {
		if cal, ok := s.engine.CachedClock(ctx, s.jwxt.BaseURL); ok {
			frame = clock.CampusFrame{OffsetMs: cal.ServerOffsetMs}
		}
	}
	campusNow := frame.CampusNow(s.clk)
	if gs.FireAt > 0 {
		diff := time.UnixMilli(gs.FireAt).Sub(campusNow)
		if diff <= time.Minute && diff > -3*time.Minute && !force {
			return
		}
	}

	probe, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	number, next, term := gs.RoundNumber, gs.AutoNext, gs.SelectionTerm
	detected, start, err := s.readRound(probe, number, next, term, campusNow)
	if ctx.Err() != nil {
		return
	}

	latest, readErr := s.store.GetGlobalSettings(ctx)
	if readErr != nil || latest.FireMode != "auto" || latest.RoundNumber != number || latest.AutoNext != next || latest.SelectionTerm != term {
		return
	}
	if err == nil {
		if detected != 0 && detected != number {
			latest.RoundNumber = detected
		}
		latest.FireAt = start
		latest.RoundCheckedAt = s.clk.NowUnixMs()
		latest.RoundSyncError = ""
	} else if errors.Is(err, jwxt.ErrSession) {
		latest.RoundSyncError = "暂无有效管理员教务会话，登录管理员教务后自动重试"
	} else {
		latest.RoundSyncError = "暂时无法核实教务批次，将自动重试"
	}
	preflightCancel, e := s.store.SaveGlobalSettings(ctx, *latest, s.clk.NowUnixMs())
	if e != nil && ctx.Err() == nil {
		log.Print("保存全局设置失败")
		return
	}
	if len(preflightCancel) > 0 && s.oms != nil {
		s.oms.CancelPreflightIDs(ctx, preflightCancel, "全局批次已变更")
	}
}

func (s *Server) readRound(ctx context.Context, number int, next bool, term string, campusNow time.Time) (int, int64, error) {
	// Strictly borrow active administrator sessions only.
	sessions, err := s.store.AdminRoundSessions(ctx)
	if err != nil {
		return 0, 0, err
	}
	for _, cipher := range sessions {
		cookie, err := s.vault.Decrypt(cipher)
		if err != nil || cookie == "" {
			continue
		}
		detected, start, err := s.jwxt.PublishedRound(ctx, cookie, number, next, campusNow, term)
		if !errors.Is(err, jwxt.ErrSession) {
			return detected, start, err
		}
	}
	return 0, 0, jwxt.ErrSession
}

func (s *Server) markCatalogSynced(ctx context.Context, now int64) {
	if err := s.store.UpdateCatalogSyncedAt(ctx, now); err != nil && ctx.Err() == nil {
		log.Print("更新课程目录同步时间失败")
	}
}
