package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"socl-x/internal/archive"
	"socl-x/internal/auth"
	"socl-x/internal/clock"
	"socl-x/internal/curriculum"
	"socl-x/internal/engineclient"
	"socl-x/internal/jwxt"
	"socl-x/internal/oms"
	"socl-x/internal/realtime"
	"socl-x/internal/reputation"
	"socl-x/internal/store"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

var allowedEndpoints = map[string]bool{
	"bxxkOper":    true,
	"xxxkOper":    true,
	"ggxxkxkOper": true,
	"bxqjhxkOper": true,
	"knjxkOper":   true,
}

type Server struct {
	store     store.Store
	authSvc   *auth.Service
	vault     *auth.Vault
	jwxt      *jwxt.Client
	portal    auth.PortalClient
	engine    *engineclient.Client
	oms       *oms.Manager
	bus       realtime.Bus
	archive    archive.Archive
	rep        *reputation.Service
	curriculum *curriculum.Service
	clk        clock.Clock
	sampleCSV string

	roundMu          sync.Mutex
	lastRoundAttempt time.Time
}

// JwxPortalAdapter bridges *jwxt.Client to auth.PortalClient without circular imports.
type JwxPortalAdapter struct {
	Client *jwxt.Client
}

func (a JwxPortalAdapter) FetchCaptcha(ctx context.Context) (string, []byte, string, error) {
	return a.Client.FetchCaptcha(ctx)
}

func (a JwxPortalAdapter) Login(ctx context.Context, tempSess, studentNo, password, captcha string) (string, error) {
	ck, err := a.Client.Login(ctx, tempSess, studentNo, password, captcha)
	if err != nil {
		if errors.Is(err, jwxt.ErrCredentials) {
			return "", auth.ErrPortalCredentials
		}
		if errors.Is(err, jwxt.ErrLoginBlocked) {
			return "", auth.ErrPortalBlocked
		}
	}
	return ck, err
}

func (a JwxPortalAdapter) AutoLogin(ctx context.Context, studentNo, password string, maxAttempts int) (string, int, error) {
	res, err := a.Client.AutoLogin(ctx, studentNo, password, maxAttempts)
	if err != nil {
		switch {
		case errors.Is(err, jwxt.ErrOCRNotConfigured):
			return "", 0, auth.ErrPortalOCRMissing
		case errors.Is(err, jwxt.ErrCredentials):
			return "", 0, auth.ErrPortalCredentials
		case errors.Is(err, jwxt.ErrLoginBlocked):
			return "", 0, auth.ErrPortalBlocked
		default:
			return "", 0, err
		}
	}
	return res.Cookie, res.Attempts, nil
}

func (a JwxPortalAdapter) AutoLoginConfigured() bool {
	return a.Client.AutoLoginConfigured()
}

func (a JwxPortalAdapter) VerifySession(ctx context.Context, cookie string) error {
	err := a.Client.VerifySession(ctx, cookie)
	if errors.Is(err, jwxt.ErrSession) {
		return auth.ErrPortalSession
	}
	return err
}

func (a JwxPortalAdapter) FetchStudentProfile(ctx context.Context, cookie string) (string, string, error) {
	id, name := a.Client.FetchStudentProfile(ctx, cookie)
	if id == "" {
		return "", name, errors.New("未识别到学号")
	}
	return id, name, nil
}

func New(
	s store.Store,
	authSvc *auth.Service,
	vault *auth.Vault,
	jwxtClient *jwxt.Client,
	engine *engineclient.Client,
	omsMgr *oms.Manager,
	bus realtime.Bus,
	arch archive.Archive,
	clk clock.Clock,
	sampleCSV string,
) *Server {
	if clk == nil {
		clk = clock.RealClock{}
	}
	return &Server{
		store:     s,
		authSvc:   authSvc,
		vault:     vault,
		jwxt:      jwxtClient,
		portal:    JwxPortalAdapter{Client: jwxtClient},
		engine:    engine,
		oms:       omsMgr,
		bus:       bus,
		archive:   arch,
		clk:       clk,
		sampleCSV: sampleCSV,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Liveness & Readiness (no catch-all reverse proxy to Next.js)
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)
	mux.HandleFunc("GET /api/readyz", s.handleReadyz)

	// Pure JWXT Verified Identity Auth (no unverified local signup / password login)
	mux.HandleFunc("GET /api/auth/captcha", s.handlePublicCaptcha)
	mux.HandleFunc("POST /api/auth/jwxt-login", s.handlePublicJwxtLogin)
	mux.HandleFunc("POST /api/auth/jwxt-session", s.handlePublicJwxtSession)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/auth/me", s.authSvc.RequireAuth(s.handleMe))

	// JWXT bind & status
	mux.HandleFunc("GET /api/jwxt/captcha", s.authSvc.RequireAuth(s.handlePublicCaptcha))
	mux.HandleFunc("POST /api/jwxt/login", s.authSvc.RequireAuth(s.requireWritable(s.handleJwxtLogin)))
	mux.HandleFunc("POST /api/jwxt/session", s.authSvc.RequireAuth(s.requireWritable(s.handleJwxtImportSession)))
	mux.HandleFunc("GET /api/jwxt/status", s.authSvc.RequireAuth(s.handleJwxtStatus))
	mux.HandleFunc("POST /api/jwxt/check", s.authSvc.RequireAuth(s.requireWritable(s.handleJwxtCheck)))

	// Settings, Courses, Timetable, Observations
	mux.HandleFunc("GET /api/settings/public", s.authSvc.RequireAuth(s.handleGetPublicSettings))
	mux.HandleFunc("PUT /api/admin/settings", s.authSvc.RequireAdmin(s.handleUpdateGlobalSettings))
	mux.HandleFunc("GET /api/timetable", s.authSvc.RequireAuth(s.handleTimetable))
	mux.HandleFunc("GET /api/courses", s.authSvc.RequireAuth(s.handleListCourses))
	mux.HandleFunc("GET /api/courses/{classId}/observations", s.authSvc.RequireAuth(s.handleCourseObservations))
	mux.HandleFunc("POST /api/courses/sync", s.authSvc.RequireAdmin(s.handleSyncCourses))
	mux.HandleFunc("POST /api/courses/import-sample", s.authSvc.RequireAdmin(s.handleImportSample))
	mux.HandleFunc("POST /api/courses/conflicts", s.authSvc.RequireAuth(s.handleConflicts))

	// Jobs
	mux.HandleFunc("GET /api/jobs", s.authSvc.RequireAuth(s.handleListJobs))
	mux.HandleFunc("POST /api/jobs", s.authSvc.RequireAuth(s.requireWritable(s.handleCreateJob)))
	mux.HandleFunc("GET /api/jobs/{id}", s.authSvc.RequireAuth(s.handleGetJob))
	mux.HandleFunc("PUT /api/jobs/{id}", s.authSvc.RequireAuth(s.requireWritable(s.handleUpdateDraftJob)))
	mux.HandleFunc("DELETE /api/jobs/{id}", s.authSvc.RequireAuth(s.requireWritable(s.handleArchiveOrDeleteJob)))
	mux.HandleFunc("POST /api/jobs/{id}/archive", s.authSvc.RequireAuth(s.requireWritable(s.handleArchiveOrDeleteJob)))
	mux.HandleFunc("GET /api/jobs/{id}/archive", s.authSvc.RequireAuth(s.handleGetJobArchive))
	mux.HandleFunc("POST /api/jobs/{id}/arm", s.authSvc.RequireAuth(s.requireWritable(s.handleArmJob)))
	mux.HandleFunc("POST /api/jobs/{id}/disarm", s.authSvc.RequireAuth(s.requireWritable(s.handleDisarmJob)))
	mux.HandleFunc("POST /api/jobs/{id}/cancel", s.authSvc.RequireAuth(s.handleCancelJob))
	mux.HandleFunc("POST /api/jobs/{id}/fire", s.authSvc.RequireAuth(s.requireWritable(s.handleFireJob)))
	mux.HandleFunc("GET /api/jobs/{id}/events", s.authSvc.RequireAuth(s.handleJobEvents))
	mux.HandleFunc("GET /api/jobs/{id}/attempts", s.authSvc.RequireAuth(s.handleJobAttempts))

	// Engine & Resumable SSE Telemetry
	mux.HandleFunc("GET /api/engine/health", s.handleEngineHealth)
	mux.HandleFunc("POST /api/engine/calibrate", s.authSvc.RequireAuth(s.requireWritable(s.handleCalibrate)))
	mux.HandleFunc("GET /api/stream", s.authSvc.RequireAuth(s.handleStream))

	// Admin
	mux.HandleFunc("GET /api/admin/overview", s.authSvc.RequireAdmin(s.handleAdminOverview))
	mux.HandleFunc("GET /api/admin/audit", s.authSvc.RequireAdmin(s.handleAdminListAudit))
	mux.HandleFunc("GET /api/admin/jobs", s.authSvc.RequireAdmin(s.handleAdminListJobs))
	mux.HandleFunc("GET /api/admin/jobs/{id}", s.authSvc.RequireAdmin(s.handleAdminGetJob))
	mux.HandleFunc("POST /api/admin/jobs/{id}/force-cancel", s.authSvc.RequireAdmin(s.handleAdminForceCancelJob))
	mux.HandleFunc("POST /api/admin/jobs/disarm-all", s.authSvc.RequireAdmin(s.handleAdminDisarmAllJobs))
	mux.HandleFunc("GET /api/admin/invites", s.authSvc.RequireAdmin(s.handleListInvites))
	mux.HandleFunc("POST /api/admin/invites", s.authSvc.RequireAdmin(s.handleCreateInvite))
	mux.HandleFunc("DELETE /api/admin/invites/{code}", s.authSvc.RequireAdmin(s.handleDeleteInvite))
	mux.HandleFunc("GET /api/admin/users", s.authSvc.RequireAdmin(s.handleListUsers))
	mux.HandleFunc("GET /api/admin/users/{id}/detail", s.authSvc.RequireAdmin(s.handleAdminGetUserDetail))
	mux.HandleFunc("POST /api/admin/users/{id}/role", s.authSvc.RequireAdmin(s.handleAdminSetUserRole))
	mux.HandleFunc("POST /api/admin/users/{id}/cancel-jobs", s.authSvc.RequireAdmin(s.handleAdminCancelUserJobs))
	mux.HandleFunc("POST /api/admin/users/{id}/clear-cooldown", s.authSvc.RequireAdmin(s.handleAdminClearUserCooldown))
	mux.HandleFunc("POST /api/admin/users/{id}/kick", s.authSvc.RequireAdmin(s.handleKickUser))
	mux.HandleFunc("POST /api/admin/users/{id}/unban", s.authSvc.RequireAdmin(s.handleUnbanUser))
	mux.HandleFunc("GET /api/admin/curriculum", s.authSvc.RequireAdmin(s.handleAdminCurriculumOverview))
	mux.HandleFunc("DELETE /api/admin/curriculum/templates/{id}", s.authSvc.RequireAdmin(s.handleAdminInvalidateTemplate))

	// Curriculum Plan, Cached Progress Snapshots & Smart Recommender
	mux.HandleFunc("GET /api/plan", s.authSvc.RequireAuth(s.handleGetPlan))
	mux.HandleFunc("POST /api/plan/sync", s.authSvc.RequireAuth(s.requireWritable(s.handleSyncPlan)))
	mux.HandleFunc("PUT /api/plan/prefs", s.authSvc.RequireAuth(s.requireWritable(s.handleSavePlanPrefs)))
	mux.HandleFunc("POST /api/recommendations", s.authSvc.RequireAuth(s.handleRecommendations))

	// Reputation Vault (on-demand decrypted single entry + Admin CMS)
	mux.HandleFunc("GET /api/reputation/{id}", s.authSvc.RequireAuth(s.handleGetReputationDetail))
	mux.HandleFunc("GET /api/admin/reputation", s.authSvc.RequireAdmin(s.handleAdminListReputation))
	mux.HandleFunc("GET /api/admin/reputation/gaps", s.authSvc.RequireAdmin(s.handleAdminReputationGaps))
	mux.HandleFunc("POST /api/admin/reputation/batch", s.authSvc.RequireAdmin(s.handleAdminBatchReputation))
	mux.HandleFunc("POST /api/admin/reputation", s.authSvc.RequireAdmin(s.handleAdminCreateReputation))
	mux.HandleFunc("GET /api/admin/reputation/{id}", s.authSvc.RequireAdmin(s.handleAdminGetReputation))
	mux.HandleFunc("PUT /api/admin/reputation/{id}", s.authSvc.RequireAdmin(s.handleAdminUpdateReputation))
	mux.HandleFunc("DELETE /api/admin/reputation/{id}", s.authSvc.RequireAdmin(s.handleAdminDeleteReputation))
	mux.HandleFunc("POST /api/admin/reputation/import/preview", s.authSvc.RequireAdmin(s.handleAdminPreviewReputationImport))
	mux.HandleFunc("POST /api/admin/reputation/import/apply", s.authSvc.RequireAdmin(s.handleAdminApplyReputationImport))
	mux.HandleFunc("GET /api/admin/reputation/backup", s.authSvc.RequireAdmin(s.handleAdminExportReputationBackup))
	mux.HandleFunc("POST /api/admin/reputation/restore", s.authSvc.RequireAdmin(s.handleAdminRestoreReputationBackup))
	mux.HandleFunc("GET /api/admin/reputation/aliases", s.authSvc.RequireAdmin(s.handleAdminListReputationAliases))
	mux.HandleFunc("POST /api/admin/reputation/aliases", s.authSvc.RequireAdmin(s.handleAdminUpsertReputationAlias))
	mux.HandleFunc("DELETE /api/admin/reputation/aliases/{id}", s.authSvc.RequireAdmin(s.handleAdminDeleteReputationAlias))
	mux.HandleFunc("GET /api/admin/reputation/audit", s.authSvc.RequireAdmin(s.handleAdminListReputationAudit))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	return dec.Decode(dst)
}

func clientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		return strings.TrimSpace(strings.Split(fwd, ",")[0])
	}
	return r.RemoteAddr
}

func (s *Server) checkRate(w http.ResponseWriter, r *http.Request, scope string, limit int64, window time.Duration) bool {
	if s.bus == nil {
		return true
	}
	ok, err := s.bus.AllowRateLimit(r.Context(), scope+":"+clientIP(r), limit, window)
	if err != nil {
		return true
	}
	if !ok {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "请求过于频繁，请稍后重试"})
		return false
	}
	return true
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	pgOK := s.store.Ping(ctx) == nil
	redisOK := s.bus != nil && s.bus.Ping(ctx) == nil
	engineOK := false
	if s.engine != nil {
		if h, err := s.engine.Health(ctx); err == nil && h.OK {
			engineOK = true
		}
	}
	mongoStatus := "ok"
	if s.archive == nil || s.archive.Ping(ctx) != nil {
		mongoStatus = "degraded"
	}

	ok := pgOK && redisOK && engineOK
	code := http.StatusOK
	if !ok {
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]any{
		"ok":       ok,
		"postgres": boolStatus(pgOK),
		"redis":    boolStatus(redisOK),
		"engine":   boolStatus(engineOK),
		"mongo":    mongoStatus,
	})
}

func boolStatus(ok bool) string {
	if ok {
		return "ok"
	}
	return "down"
}
