package memory

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"

	"github.com/google/uuid"
	"socl-x/internal/store"
)

var _ store.Store = (*Store)(nil)

type Store struct {
	mu sync.Mutex

	users    map[string]store.User
	byName   map[string]string
	sessions map[string]sessionRec
	invites  map[string]store.InviteCode
	accounts map[string]store.JwxtAccount
	settings store.GlobalSettings
	courses  []store.Course
	jobs     map[string]store.Job
	targets  map[string][]store.JobTarget
	attempts map[string][]store.Attempt
	events   map[string][]store.JobEvent
	outbox   []store.OutboxEntry
	prefs    map[string]store.AcademicPrefs
	audits   []store.AdminAuditLog
	nextID   int64
}

type sessionRec struct {
	userID    string
	expiresAt int64
}

func New() *Store {
	return &Store{
		users:    make(map[string]store.User),
		byName:   make(map[string]string),
		sessions: make(map[string]sessionRec),
		invites:  make(map[string]store.InviteCode),
		accounts: make(map[string]store.JwxtAccount),
		settings: store.GlobalSettings{
			SelectionTerm:         "2026-2027-2",
			RoundNumber:           4,
			FireMode:              "auto",
			LeadMs:                20,
			WaveIntervalMs:        35,
			MaxWaves:              12,
			MaxConcurrentGroups:   2,
			MaxArmedJobsPerUser:   8,
			CurriculumCooldownMin: 10,
			AnnouncementLevel:     "info",
			Version:               1,
		},
		jobs:     make(map[string]store.Job),
		targets:  make(map[string][]store.JobTarget),
		attempts: make(map[string][]store.Attempt),
		events:   make(map[string][]store.JobEvent),
		prefs:    make(map[string]store.AcademicPrefs),
		nextID:   1,
	}
}

func (s *Store) Ping(context.Context) error { return nil }
func (s *Store) Close()                     {}

func (s *Store) cloneJobLocked(id string) store.Job {
	j := s.jobs[id]
	ts := s.targets[id]
	j.Targets = append([]store.JobTarget(nil), ts...)
	return j
}

func (s *Store) EnrollOrGetUser(_ context.Context, studentNo, displayName, role, inviteCode string, inviteRequired, isAdmin bool, nowMs int64) (*store.User, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if uid, ok := s.byName[studentNo]; ok {
		u := s.users[uid]
		if u.Disabled {
			return nil, "", store.ErrForbidden
		}
		if isAdmin && u.Role != "admin" {
			u.Role = "admin"
		}
		if displayName != "" && u.DisplayName != displayName {
			u.DisplayName = displayName
		}
		s.users[uid] = u
		return &u, "", nil
	}
	if inviteRequired && !isAdmin {
		ic, ok := s.invites[inviteCode]
		if !ok || (ic.MaxUses > 0 && ic.UsedCount >= ic.MaxUses) || (ic.ExpiresAt > 0 && ic.ExpiresAt <= nowMs) {
			return nil, "", errors.New("邀请码无效或已过期")
		}
		ic.UsedCount++
		s.invites[inviteCode] = ic
	}
	if isAdmin {
		role = "admin"
	} else if role == "" {
		role = "user"
	}
	u := store.User{
		ID:          uuid.NewString(),
		Username:    studentNo,
		DisplayName: displayName,
		Role:        role,
		CreatedAt:   nowMs,
	}
	s.users[u.ID] = u
	s.byName[studentNo] = u.ID
	return &u, "", nil
}

func (s *Store) GetUserByID(_ context.Context, id string) (*store.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &u, nil
}

func (s *Store) GetUserByUsername(_ context.Context, username string) (*store.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	uid, ok := s.byName[username]
	if !ok {
		return nil, store.ErrNotFound
	}
	u := s.users[uid]
	return &u, nil
}

func (s *Store) CreateSession(_ context.Context, tokenHash, userID string, expiresAtMs, _ int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[tokenHash] = sessionRec{userID: userID, expiresAt: expiresAtMs}
	return nil
}

func (s *Store) GetSessionUser(_ context.Context, tokenHash string, nowMs int64) (*store.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.sessions[tokenHash]
	if !ok || rec.expiresAt <= nowMs {
		return nil, store.ErrNotFound
	}
	u, ok := s.users[rec.userID]
	if !ok || u.Disabled {
		return nil, store.ErrNotFound
	}
	return &u, nil
}

func (s *Store) DeleteSession(_ context.Context, tokenHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, tokenHash)
	return nil
}

func (s *Store) ListUsersForAdmin(context.Context) ([]store.AdminUserSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]store.AdminUserSummary, 0, len(s.users))
	for _, u := range s.users {
		st := store.JwxtDisconnected
		var lastVerified int64
		if a, ok := s.accounts[u.ID]; ok {
			st = a.Status
			lastVerified = a.LastVerifiedAt
		}
		armed, total, succeeded := 0, 0, 0
		for _, j := range s.jobs {
			if j.UserID != u.ID {
				continue
			}
			if !j.Archived {
				total++
			}
			if j.Status == store.JobSucceeded {
				succeeded++
			}
			if j.Status == store.JobArmed || j.Status == store.JobRunningPreflight || j.Status == store.JobRunningDispatched {
				armed++
			}
		}
		out = append(out, store.AdminUserSummary{
			User:           u,
			JwxtStatus:     st,
			ArmedJobs:      armed,
			TotalJobs:      total,
			SucceededJobs:  succeeded,
			LastVerifiedAt: lastVerified,
		})
	}
	return out, nil
}

func (s *Store) KickUser(_ context.Context, userID string, nowMs int64) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return nil, store.ErrNotFound
	}
	u.Disabled = true
	s.users[userID] = u
	for tok, rec := range s.sessions {
		if rec.userID == userID {
			delete(s.sessions, tok)
		}
	}
	if a, ok := s.accounts[userID]; ok {
		a.Version++
		a.UpdatedAt = nowMs
		s.accounts[userID] = a
	}
	var ids []string
	for id, j := range s.jobs {
		if j.UserID != userID {
			continue
		}
		if j.Status == store.JobArmed || j.Status == store.JobRunningPreflight || j.Status == store.JobRunningDispatched {
			ids = append(ids, id)
			if j.Status != store.JobRunningDispatched {
				filled, total := s.groupCountsLocked(id)
				if filled > 0 {
					if filled == total {
						j.Status = store.JobSucceeded
					} else {
						j.Status = store.JobPartial
					}
					ts := s.targets[id]
					for i := range ts {
						if ts[i].Status == store.TargetPending {
							ts[i].Status = store.TargetFailed
							ts[i].LastError = "账号已禁用"
							ts[i].UpdatedAt = nowMs
						}
					}
					s.targets[id] = ts
				} else {
					j.Status = store.JobCancelled
				}
			}
			j.LastError = "账号已禁用"
			j.Version++
			j.UpdatedAt = nowMs
			s.jobs[id] = j
		}
	}
	return ids, nil
}

func (s *Store) UnbanUser(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return store.ErrNotFound
	}
	u.Disabled = false
	s.users[userID] = u
	return nil
}

func (s *Store) CreateInviteCode(_ context.Context, ic store.InviteCode) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.invites[ic.Code]; exists {
		return store.ErrConflict
	}
	s.invites[ic.Code] = ic
	return nil
}

func (s *Store) ListInviteCodes(context.Context) ([]store.InviteCode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]store.InviteCode, 0, len(s.invites))
	for _, ic := range s.invites {
		out = append(out, ic)
	}
	return out, nil
}

func (s *Store) DeleteInviteCode(_ context.Context, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.invites, code)
	return nil
}

func (s *Store) UpsertJwxtAccount(_ context.Context, acc store.JwxtAccount) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if prev, ok := s.accounts[acc.UserID]; ok {
		if acc.PasswordCiphertext == "" {
			acc.PasswordCiphertext = prev.PasswordCiphertext
		}
		acc.Version = prev.Version + 1
	} else {
		acc.Version = 1
	}
	s.accounts[acc.UserID] = acc
	return nil
}

func (s *Store) GetJwxtAccount(_ context.Context, userID string) (*store.JwxtAccount, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[userID]
	if !ok {
		return nil, store.ErrNotFound
	}
	return &a, nil
}

func (s *Store) SaveSessionCheck(_ context.Context, expected store.JwxtAccount, cookieCipher, status, lastErr string, verifiedAtMs int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u, ok := s.users[expected.UserID]; !ok || u.Disabled {
		return false, nil
	}
	cur, ok := s.accounts[expected.UserID]
	if !ok || cur.Version != expected.Version {
		return false, nil
	}
	cur.SessionCookieCiphertext = cookieCipher
	cur.Status = status
	cur.LastError = lastErr
	if status == store.JwxtActive {
		cur.LastVerifiedAt = verifiedAtMs
	}
	cur.Version++
	cur.UpdatedAt = verifiedAtMs
	s.accounts[expected.UserID] = cur
	return true, nil
}

func (s *Store) HeartbeatUsers(context.Context) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	for uid, a := range s.accounts {
		u := s.users[uid]
		if !u.Disabled && (a.Status == store.JwxtActive || (a.Status == store.JwxtExpired && a.PasswordCiphertext != "")) {
			ids = append(ids, uid)
		}
	}
	return ids, nil
}

func (s *Store) AdminRoundSessions(context.Context) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for uid, a := range s.accounts {
		u := s.users[uid]
		if !u.Disabled && u.Role == "admin" && a.Status == store.JwxtActive && a.SessionCookieCiphertext != "" {
			out = append(out, a.SessionCookieCiphertext)
		}
	}
	return out, nil
}

func (s *Store) GetGlobalSettings(context.Context) (*store.GlobalSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	gs := s.settings
	return &gs, nil
}

func (s *Store) SaveGlobalSettings(_ context.Context, gs store.GlobalSettings, nowMs int64) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if gs.RoundNumber < 2 || gs.RoundNumber > 5 {
		return nil, errors.New("轮次超出范围")
	}
	old := s.settings
	gs.Version = old.Version + 1
	s.settings = gs
	changed := gs.RoundNumber != old.RoundNumber || gs.FireMode != old.FireMode || gs.FireAt == 0 || (old.FireAt != 0 && gs.FireAt != old.FireAt)
	var preflight []string
	for id, j := range s.jobs {
		if j.Mode != "scheduled" || j.PersonalRound != 0 {
			continue
		}
		if j.Status == store.JobDraft || j.Status == store.JobArmed {
			if changed {
				j.Status = store.JobDraft
			}
			j.FireAt = gs.FireAt
			j.LeadMs = gs.LeadMs
			j.WaveIntervalMs = gs.WaveIntervalMs
			j.MaxWaves = gs.MaxWaves
			j.MaxConcurrentGroups = gs.MaxConcurrentGroups
			j.Version++
			j.UpdatedAt = nowMs
			s.jobs[id] = j
		} else if changed && j.Status == store.JobRunningPreflight {
			preflight = append(preflight, id)
		}
	}
	return preflight, nil
}

func (s *Store) UpdateCatalogSyncedAt(_ context.Context, nowMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings.CatalogSyncedAt = nowMs
	return nil
}

func (s *Store) ReplaceGlobalCourses(_ context.Context, courses []store.Course, nowMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.courses = make([]store.Course, len(courses))
	for i, c := range courses {
		c.ObservedAt = nowMs
		s.courses[i] = c
	}
	return nil
}

func (s *Store) ListGlobalCourses(context.Context) ([]store.Course, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]store.Course, len(s.courses))
	copy(out, s.courses)
	return out, nil
}

func (s *Store) CreateJob(_ context.Context, j store.Job, targets []store.JobTarget, nowMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j.WatchPolicy == "" {
		j.WatchPolicy = store.WatchSingleShot
	}
	j.Version = 1
	j.CreatedAt = nowMs
	j.UpdatedAt = nowMs
	s.jobs[j.ID] = j
	ts := make([]store.JobTarget, len(targets))
	for i, t := range targets {
		t.JobID = j.ID
		t.Status = store.TargetPending
		t.UpdatedAt = nowMs
		ts[i] = t
	}
	s.targets[j.ID] = ts
	return nil
}

func (s *Store) UpdateDraftJob(_ context.Context, userID, jobID, name, mode, watchPolicy string, fallbackOnConflict bool, watchIntervalMs int, targets []store.JobTarget, nowMs int64) (*store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.UserID != userID {
		return nil, store.ErrNotFound
	}
	if j.Status != store.JobDraft || j.DispatchedAt > 0 || len(s.attempts[jobID]) > 0 {
		return nil, store.ErrConflict
	}
	j.Name = name
	j.Mode = mode
	j.WatchPolicy = watchPolicy
	j.FallbackOnConflict = fallbackOnConflict
	j.WatchIntervalMs = watchIntervalMs
	j.Version++
	j.UpdatedAt = nowMs
	s.jobs[jobID] = j
	ts := make([]store.JobTarget, len(targets))
	for i, t := range targets {
		t.JobID = jobID
		t.Status = store.TargetPending
		t.UpdatedAt = nowMs
		ts[i] = t
	}
	s.targets[jobID] = ts
	cp := s.cloneJobLocked(jobID)
	return &cp, nil
}

func (s *Store) GetJob(_ context.Context, userID, jobID string) (*store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.UserID != userID {
		return nil, store.ErrNotFound
	}
	cp := s.cloneJobLocked(jobID)
	return &cp, nil
}

func (s *Store) ListJobsByUser(_ context.Context, userID string, includeArchived bool) ([]store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.Job
	for id, j := range s.jobs {
		if j.UserID != userID {
			continue
		}
		if !includeArchived && (j.Archived || j.Status == store.JobArchived) {
			continue
		}
		out = append(out, s.cloneJobLocked(id))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out, nil
}

func (s *Store) ListArmedJobs(context.Context) ([]store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.Job
	for id, j := range s.jobs {
		u := s.users[j.UserID]
		if j.Status == store.JobArmed && !j.Archived && !u.Disabled {
			cp := s.cloneJobLocked(id)
			cp.UserRole = u.Role
			out = append(out, cp)
		}
	}
	return out, nil
}

func (s *Store) hasPendingLocked(jobID string) bool {
	for _, t := range s.targets[jobID] {
		if t.Status == store.TargetPending {
			return true
		}
	}
	return false
}

func (s *Store) ArmDraft(_ context.Context, userID, jobID string, expectedFireAt, nowMs int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.UserID != userID || j.Status != store.JobDraft || j.DispatchedAt > 0 || len(s.attempts[jobID]) > 0 {
		return false, nil
	}
	if j.Mode == "scheduled" && j.FireAt != expectedFireAt {
		return false, nil
	}
	if !s.hasPendingLocked(jobID) {
		return false, nil
	}
	j.Status = store.JobArmed
	j.Version++
	j.UpdatedAt = nowMs
	s.jobs[jobID] = j
	return true, nil
}

func (s *Store) DisarmPending(_ context.Context, userID, jobID string, nowMs int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.UserID != userID || j.Status != store.JobArmed {
		return false, nil
	}
	j.Status = store.JobDraft
	j.Version++
	j.UpdatedAt = nowMs
	s.jobs[jobID] = j
	return true, nil
}

func (s *Store) ClaimScheduled(_ context.Context, jobID, runID string, nowMs int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.Status != store.JobArmed || j.Mode != "scheduled" || j.DispatchedAt > 0 || len(s.attempts[jobID]) > 0 || !s.hasPendingLocked(jobID) {
		return false, nil
	}
	j.Status = store.JobRunningPreflight
	j.RunID = runID
	j.LastError = ""
	j.Version++
	j.UpdatedAt = nowMs
	s.jobs[jobID] = j
	return true, nil
}

func (s *Store) ClaimWatch(_ context.Context, jobID, runID string, nowMs int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.Status != store.JobArmed || j.Mode != "watch" || j.DispatchedAt > 0 || !s.hasPendingLocked(jobID) {
		return false, nil
	}
	j.Status = store.JobRunningPreflight
	j.RunID = runID
	j.LastEngineSeq = 0
	j.LastError = ""
	j.Version++
	j.UpdatedAt = nowMs
	s.jobs[jobID] = j
	return true, nil
}

func (s *Store) ClaimImmediate(_ context.Context, userID, jobID, runID string, nowMs int64) (*store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.UserID != userID {
		return nil, store.ErrNotFound
	}
	valid := j.Status == store.JobDraft || j.Status == store.JobFailed || (j.Status == store.JobArmed && j.Mode != "scheduled")
	if !valid || j.DispatchedAt > 0 || len(s.attempts[jobID]) > 0 || !s.hasPendingLocked(jobID) {
		return nil, store.ErrConflict
	}
	j.Status = store.JobRunningPreflight
	j.RunID = runID
	j.LastError = ""
	j.Version++
	j.UpdatedAt = nowMs
	s.jobs[jobID] = j
	cp := s.cloneJobLocked(jobID)
	return &cp, nil
}

func (s *Store) MarkDispatched(_ context.Context, jobID, runID string, nowMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.RunID != runID || j.Status != store.JobRunningPreflight || j.DispatchedAt > 0 {
		return store.ErrConflict
	}
	j.Status = store.JobRunningDispatched
	j.DispatchedAt = nowMs
	j.Version++
	j.UpdatedAt = nowMs
	s.jobs[jobID] = j
	return nil
}

func (s *Store) RecordAttemptAndTransition(_ context.Context, a store.Attempt, markGroupFilled bool, lastSeq uint64, nowMs int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, prev := range s.attempts[a.JobID] {
		if prev.RunID == a.RunID && prev.EngineSeq == a.EngineSeq {
			return false, nil
		}
	}
	a.ID = s.nextID
	s.nextID++
	s.attempts[a.JobID] = append(s.attempts[a.JobID], a)
	ts := s.targets[a.JobID]
	for i := range ts {
		if markGroupFilled {
			if ts[i].ID == a.TargetID {
				ts[i].Status = store.TargetSubmitted
				ts[i].LastError = ""
				ts[i].UpdatedAt = nowMs
			} else if ts[i].GroupKey == a.GroupKey && ts[i].Status == store.TargetPending {
				ts[i].Status = store.TargetSkipped
				ts[i].UpdatedAt = nowMs
			}
		} else if a.Outcome != "not_open_yet" && ts[i].ID == a.TargetID && ts[i].Status == store.TargetPending {
			ts[i].Status = store.TargetFailed
			ts[i].LastError = a.Message
			ts[i].UpdatedAt = nowMs
		}
	}
	s.targets[a.JobID] = ts
	if j, ok := s.jobs[a.JobID]; ok && j.RunID == a.RunID {
		if lastSeq > j.LastEngineSeq {
			j.LastEngineSeq = lastSeq
		}
		j.UpdatedAt = nowMs
		s.jobs[a.JobID] = j
	}
	return true, nil
}

func (s *Store) UpdateEngineCursor(_ context.Context, jobID, runID string, lastSeq uint64, nowMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if ok && j.RunID == runID && lastSeq > j.LastEngineSeq {
		j.LastEngineSeq = lastSeq
		j.UpdatedAt = nowMs
		s.jobs[jobID] = j
	}
	return nil
}

func (s *Store) UpdateTargetFailure(_ context.Context, targetID, reason string, nowMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for jobID, ts := range s.targets {
		for i := range ts {
			if ts[i].ID == targetID && ts[i].Status == store.TargetPending {
				ts[i].Status = store.TargetFailed
				ts[i].LastError = reason
				ts[i].UpdatedAt = nowMs
				s.targets[jobID] = ts
				return nil
			}
		}
	}
	return nil
}

func (s *Store) FinalizePreflightFailure(_ context.Context, jobID, runID, status, reason string, nowMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.RunID != runID || j.Status != store.JobRunningPreflight || j.DispatchedAt > 0 {
		return nil
	}
	filled, total := s.groupCountsLocked(jobID)
	eff := status
	if filled > 0 {
		if filled == total {
			eff = store.JobSucceeded
		} else {
			eff = store.JobPartial
		}
		ts := s.targets[jobID]
		for i := range ts {
			if ts[i].Status == store.TargetPending {
				ts[i].Status = store.TargetFailed
				if reason != "" {
					ts[i].LastError = reason
				} else if ts[i].LastError == "" {
					ts[i].LastError = "预检失败"
				}
				ts[i].UpdatedAt = nowMs
			}
		}
		s.targets[jobID] = ts
	}
	j.Status = eff
	j.LastError = reason
	j.Version++
	j.UpdatedAt = nowMs
	s.jobs[jobID] = j
	return nil
}

func (s *Store) groupCountsLocked(jobID string) (filled, total int) {
	all := map[string]bool{}
	done := map[string]bool{}
	for _, t := range s.targets[jobID] {
		all[t.GroupKey] = true
		if t.Status == store.TargetSubmitted {
			done[t.GroupKey] = true
		}
	}
	return len(done), len(all)
}

func (s *Store) FinalizeAfterEngine(_ context.Context, jobID, runID, status, reason string, lastSeq uint64, markReconciling bool, nowMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.RunID != runID || (j.Status != store.JobRunningDispatched && j.Status != store.JobReconciling) {
		return nil
	}
	ts := s.targets[jobID]
	for i := range ts {
		if ts[i].Status == store.TargetPending {
			ts[i].Status = store.TargetFailed
			if ts[i].LastError == "" {
				ts[i].LastError = "未完成提交"
			}
			ts[i].UpdatedAt = nowMs
		}
	}
	s.targets[jobID] = ts
	filled, total := s.groupCountsLocked(jobID)
	eff := status
	if markReconciling {
		eff = store.JobReconciling
	} else if filled > 0 && filled == total {
		eff = store.JobSucceeded
	} else if filled > 0 {
		eff = store.JobPartial
	}
	j.Status = eff
	if reason != "" {
		j.LastError = reason
	}
	if lastSeq > j.LastEngineSeq {
		j.LastEngineSeq = lastSeq
	}
	j.Version++
	j.UpdatedAt = nowMs
	s.jobs[jobID] = j
	return nil
}

func (s *Store) CancelJob(_ context.Context, userID, jobID, reason string, nowMs int64) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.UserID != userID {
		return "", store.ErrNotFound
	}
	prev := j.Status
	switch prev {
	case store.JobArmed, store.JobRunningPreflight:
		filled, total := s.groupCountsLocked(jobID)
		nextStatus := store.JobCancelled
		if filled > 0 {
			if filled == total {
				nextStatus = store.JobSucceeded
			} else {
				nextStatus = store.JobPartial
			}
			ts := s.targets[jobID]
			for i := range ts {
				if ts[i].Status == store.TargetPending {
					ts[i].Status = store.TargetFailed
					ts[i].LastError = reason
					ts[i].UpdatedAt = nowMs
				}
			}
			s.targets[jobID] = ts
		}
		j.Status = nextStatus
		j.LastError = reason
		j.Version++
		j.UpdatedAt = nowMs
		s.jobs[jobID] = j
	case store.JobRunningDispatched:
		j.LastError = reason
		j.Version++
		j.UpdatedAt = nowMs
		s.jobs[jobID] = j
	default:
		return prev, store.ErrConflict
	}
	return prev, nil
}

func (s *Store) ApplyReconciliation(_ context.Context, jobID, runID string, updates []store.ReconciliationUpdate, finalStatus string, nowMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ts := s.targets[jobID]
	for _, u := range updates {
		for i := range ts {
			if u.Confirmed {
				if ts[i].ID == u.TargetID {
					ts[i].Status = store.TargetSubmitted
					ts[i].ReconcileLevel = u.ReconcileLevel
					ts[i].LastError = ""
					ts[i].UpdatedAt = nowMs
				} else if ts[i].GroupKey == u.GroupKey && ts[i].Status == store.TargetPending {
					ts[i].Status = store.TargetSkipped
					ts[i].UpdatedAt = nowMs
				}
			} else if ts[i].ID == u.TargetID {
				ts[i].ReconcileLevel = u.ReconcileLevel
				ts[i].UpdatedAt = nowMs
			}
		}
	}
	s.targets[jobID] = ts
	j, ok := s.jobs[jobID]
	if !ok || j.RunID != runID {
		return nil
	}
	filled, total := s.groupCountsLocked(jobID)
	eff := finalStatus
	if filled > 0 && filled == total {
		eff = store.JobSucceeded
	} else if filled > 0 {
		eff = store.JobPartial
	}
	j.Status = eff
	j.Version++
	j.UpdatedAt = nowMs
	s.jobs[jobID] = j
	return nil
}

func (s *Store) RearmWatchJob(_ context.Context, jobID string, nowMs int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.Mode != "watch" || j.WatchPolicy != store.WatchContinuous || (j.Status != store.JobFailed && j.Status != store.JobPartial) {
		return false, nil
	}
	filledGroups := map[string]bool{}
	for _, t := range s.targets[jobID] {
		if t.Status == store.TargetSubmitted {
			filledGroups[t.GroupKey] = true
		}
	}
	ts := s.targets[jobID]
	remaining := 0
	for i := range ts {
		if !filledGroups[ts[i].GroupKey] {
			ts[i].Status = store.TargetPending
			ts[i].ReconcileLevel = ""
			ts[i].LastError = ""
			ts[i].UpdatedAt = nowMs
			remaining++
		}
	}
	if remaining == 0 {
		return false, nil
	}
	s.targets[jobID] = ts
	j.Status = store.JobArmed
	j.DispatchedAt = 0
	j.LastEngineSeq = 0
	j.LastError = ""
	j.Version++
	j.UpdatedAt = nowMs
	s.jobs[jobID] = j
	return true, nil
}

func (s *Store) ArchiveOrDeleteJob(_ context.Context, userID, jobID string, nowMs int64) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.UserID != userID {
		return "", store.ErrNotFound
	}
	if j.Status == store.JobRunningPreflight || j.Status == store.JobRunningDispatched || j.Status == store.JobReconciling {
		return "", store.ErrConflict
	}
	submitted := false
	for _, t := range s.targets[jobID] {
		if t.Status == store.TargetSubmitted {
			submitted = true
			break
		}
	}
	if j.DispatchedAt > 0 || len(s.attempts[jobID]) > 0 || j.RunID != "" || submitted || j.Status == store.JobSucceeded || j.Status == store.JobPartial {
		j.Status = store.JobArchived
		j.Archived = true
		j.Version++
		j.UpdatedAt = nowMs
		s.jobs[jobID] = j
		return "archived", nil
	}
	delete(s.jobs, jobID)
	delete(s.targets, jobID)
	delete(s.events, jobID)
	return "deleted", nil
}

func (s *Store) RecoverPreflightOrphans(_ context.Context, nowMs int64) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for id, j := range s.jobs {
		if j.Status == store.JobRunningPreflight && j.DispatchedAt == 0 {
			filled, total := s.groupCountsLocked(id)
			if filled > 0 {
				if filled == total {
					j.Status = store.JobSucceeded
				} else {
					j.Status = store.JobPartial
				}
				ts := s.targets[id]
				for i := range ts {
					if ts[i].Status == store.TargetPending {
						ts[i].Status = store.TargetFailed
						ts[i].LastError = "服务重启前预检中断，未继续提交"
						ts[i].UpdatedAt = nowMs
					}
				}
				s.targets[id] = ts
			} else {
				j.Status = store.JobFailed
			}
			j.LastError = "服务重启前预检中断，未提交选课"
			j.Version++
			j.UpdatedAt = nowMs
			s.jobs[id] = j
			n++
		}
	}
	return n, nil
}

func (s *Store) ListDispatchedOrphans(context.Context) ([]store.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []store.Job
	for id, j := range s.jobs {
		if j.Status == store.JobRunningDispatched || j.Status == store.JobReconciling {
			out = append(out, s.cloneJobLocked(id))
		}
	}
	return out, nil
}

func (s *Store) AddJobEvent(_ context.Context, e store.JobEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e.ID = s.nextID
	s.nextID++
	s.events[e.JobID] = append(s.events[e.JobID], e)
	return nil
}

func (s *Store) JobEvents(_ context.Context, userID, jobID string) ([]store.JobEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.UserID != userID {
		return nil, store.ErrNotFound
	}
	evs := s.events[jobID]
	out := make([]store.JobEvent, len(evs))
	for i := range evs {
		out[i] = evs[len(evs)-1-i]
	}
	return out, nil
}

func (s *Store) ListAttempts(_ context.Context, userID, jobID string) ([]store.Attempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok || j.UserID != userID {
		return nil, store.ErrNotFound
	}
	atts := s.attempts[jobID]
	out := make([]store.Attempt, len(atts))
	for i := range atts {
		out[i] = atts[len(atts)-1-i]
	}
	return out, nil
}

func (s *Store) EnqueueOutbox(_ context.Context, kind string, payload []byte, nowMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.outbox = append(s.outbox, store.OutboxEntry{
		ID:          s.nextID,
		Kind:        kind,
		Payload:     json.RawMessage(append([]byte(nil), payload...)),
		AvailableAt: nowMs,
		CreatedAt:   nowMs,
	})
	s.nextID++
	return nil
}

func (s *Store) ClaimOutboxBatch(_ context.Context, limit int, nowMs int64) ([]store.OutboxEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit <= 0 {
		limit = 20
	}
	var out []store.OutboxEntry
	for i := range s.outbox {
		if s.outbox[i].AvailableAt <= nowMs && s.outbox[i].Attempts < 10 {
			s.outbox[i].AvailableAt = nowMs + 30_000
			out = append(out, s.outbox[i])
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (s *Store) CompleteOutbox(_ context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, e := range s.outbox {
		if e.ID == id {
			s.outbox = append(s.outbox[:i], s.outbox[i+1:]...)
			return nil
		}
	}
	return nil
}

func (s *Store) RetryOutbox(_ context.Context, id int64, nextAvailableMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.outbox {
		if s.outbox[i].ID == id {
			s.outbox[i].Attempts++
			s.outbox[i].AvailableAt = nextAvailableMs
			return nil
		}
	}
	return nil
}

func (s *Store) GetAcademicPrefs(_ context.Context, userID string) (*store.AcademicPrefs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.prefs[userID]
	if !ok {
		return nil, nil
	}
	cp := p
	return &cp, nil
}

func (s *Store) UpsertAcademicPrefs(_ context.Context, p store.AcademicPrefs) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.prefs == nil {
		s.prefs = make(map[string]store.AcademicPrefs)
	}
	s.prefs[p.UserID] = p
	return nil
}

func (s *Store) SetUserRole(_ context.Context, userID, role string, _ int64) error {
	if role != "user" && role != "admin" {
		return errors.New("无效的用户角色")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return store.ErrNotFound
	}
	if u.Role == "admin" && role == "user" && !u.Disabled {
		activeAdmins := 0
		for _, cand := range s.users {
			if cand.Role == "admin" && !cand.Disabled {
				activeAdmins++
			}
		}
		if activeAdmins <= 1 {
			return errors.New("至少保留一名启用状态的管理员")
		}
	}
	u.Role = role
	s.users[userID] = u
	return nil
}

func (s *Store) CountActiveArmedJobsByUser(_ context.Context, userID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, j := range s.jobs {
		if j.UserID == userID && (j.Status == store.JobArmed || j.Status == store.JobRunningPreflight || j.Status == store.JobRunningDispatched) {
			n++
		}
	}
	return n, nil
}

func (s *Store) ListAllJobsForAdmin(_ context.Context, f store.AdminJobFilter) ([]store.AdminJobSummary, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := strings.ToLower(strings.TrimSpace(f.Username))
	all := make([]store.AdminJobSummary, 0, len(s.jobs))
	for id, j := range s.jobs {
		if !f.IncludeArchived && j.Archived {
			continue
		}
		if f.Status != "" && j.Status != f.Status {
			continue
		}
		if f.Mode != "" && j.Mode != f.Mode {
			continue
		}
		u := s.users[j.UserID]
		if q != "" && !strings.Contains(strings.ToLower(u.Username), q) &&
			!strings.Contains(strings.ToLower(u.DisplayName), q) &&
			!strings.Contains(strings.ToLower(j.Name), q) {
			continue
		}
		cl := s.cloneJobLocked(id)
		all = append(all, store.AdminJobSummary{
			Job:         cl,
			Username:    u.Username,
			DisplayName: u.DisplayName,
		})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].UpdatedAt > all[j].UpdatedAt })
	total := len(all)
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		return []store.AdminJobSummary{}, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return all[offset:end], total, nil
}

func (s *Store) GetJobForAdmin(_ context.Context, jobID string) (*store.AdminJobSummary, []store.Attempt, []store.JobEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[jobID]
	if !ok {
		return nil, nil, nil, store.ErrNotFound
	}
	u := s.users[j.UserID]
	sum := store.AdminJobSummary{
		Job:         s.cloneJobLocked(jobID),
		Username:    u.Username,
		DisplayName: u.DisplayName,
	}
	atts := append([]store.Attempt(nil), s.attempts[jobID]...)
	evts := append([]store.JobEvent(nil), s.events[jobID]...)
	return &sum, atts, evts, nil
}

func (s *Store) AdminForceCancelJob(ctx context.Context, jobID, reason string, nowMs int64) (string, string, error) {
	s.mu.Lock()
	j, ok := s.jobs[jobID]
	s.mu.Unlock()
	if !ok {
		return "", "", store.ErrNotFound
	}
	prev, err := s.CancelJob(ctx, j.UserID, jobID, reason, nowMs)
	return j.UserID, prev, err
}

func (s *Store) AdminDisarmGlobalArmedJobs(_ context.Context, reason string, nowMs int64) (int, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	affected := 0
	var preflight []string
	for id, j := range s.jobs {
		if j.Status == store.JobArmed {
			j.Status = store.JobDraft
			j.LastError = reason
			j.Version++
			j.UpdatedAt = nowMs
			s.jobs[id] = j
			affected++
		} else if j.Status == store.JobRunningPreflight {
			preflight = append(preflight, id)
		}
	}
	return affected, preflight, nil
}

func (s *Store) GetAdminOverviewStats(_ context.Context) (*store.AdminOverviewStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	stats := &store.AdminOverviewStats{
		CatalogCourses: len(s.courses),
		TotalInvites:   len(s.invites),
		JobsByStatus:   map[string]int{},
		TotalAuditLogs: len(s.audits),
	}
	for _, u := range s.users {
		stats.TotalUsers++
		if u.Disabled {
			stats.DisabledUsers++
		} else {
			stats.ActiveUsers++
			if u.Role == "admin" {
				stats.AdminUsers++
			}
		}
	}
	for _, a := range s.accounts {
		if a.Status == store.JwxtActive {
			stats.ConnectedJwxt++
		}
	}
	for _, ic := range s.invites {
		if ic.MaxUses == 0 || ic.UsedCount < ic.MaxUses {
			stats.ActiveInvites++
		}
	}
	for _, j := range s.jobs {
		stats.TotalJobs++
		stats.JobsByStatus[j.Status]++
	}
	return stats, nil
}

func (s *Store) InsertAdminAudit(_ context.Context, log store.AdminAuditLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	log.ID = s.nextID
	s.nextID++
	s.audits = append(s.audits, log)
	return nil
}

func (s *Store) ListAdminAudit(_ context.Context, f store.AdminAuditFilter) ([]store.AdminAuditLog, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor := strings.ToLower(strings.TrimSpace(f.Actor))
	q := strings.ToLower(strings.TrimSpace(f.Query))
	filtered := make([]store.AdminAuditLog, 0, len(s.audits))
	for i := len(s.audits) - 1; i >= 0; i-- {
		l := s.audits[i]
		if f.Module != "" && l.Module != f.Module {
			continue
		}
		if actor != "" && !strings.Contains(strings.ToLower(l.ActorName), actor) && !strings.Contains(strings.ToLower(l.ActorID), actor) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(l.Action), q) &&
			!strings.Contains(strings.ToLower(l.TargetLabel), q) &&
			!strings.Contains(strings.ToLower(l.Reason), q) &&
			!strings.Contains(strings.ToLower(l.Summary), q) {
			continue
		}
		filtered = append(filtered, l)
	}
	total := len(filtered)
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		return []store.AdminAuditLog{}, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return filtered[offset:end], total, nil
}
