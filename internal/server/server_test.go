package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"socl-x/internal/archive"
	"socl-x/internal/auth"
	"socl-x/internal/clock"
	"socl-x/internal/jwxt"
	"socl-x/internal/realtime"
	"socl-x/internal/store"
	"socl-x/internal/store/memory"
)

func newTestServer() (*Server, *memory.Store, *realtime.MemoryBus, *auth.Service) {
	st := memory.New()
	bus := realtime.NewMemory()
	arch := archive.NewMemory()
	cfg := auth.SecurityConfig{Env: "test", SecretKey: strings.Repeat("z", 32), Admins: map[string]bool{"admin": true}, CookiePath: "/"}
	vault, _ := auth.NewVault(cfg.SecretKey)
	authSvc := auth.NewService(st, vault, cfg)
	srv := New(st, authSvc, vault, jwxt.NewClient("http://127.0.0.1:9"), nil, nil, bus, arch, clock.RealClock{}, "")
	return srv, st, bus, authSvc
}

func TestReadyzAndEngineHealthFailHonest(t *testing.T) {
	srv, _, _, _ := newTestServer()
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when engine nil, got %d (%s)", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/engine/health", nil))
	if rec2.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on /api/engine/health when engine nil, got %d", rec2.Code)
	}
}

func TestSettingsAutoNextToggleWithoutRoundNumber(t *testing.T) {
	srv, st, _, _ := newTestServer()
	h := srv.Handler()

	u, _, _ := st.EnrollOrGetUser(context.Background(), "admin", "Admin", "admin", "", false, true, 1)
	rawTok := "adm-tok"
	_ = st.CreateSession(context.Background(), auth.HashSessionToken(rawTok), u.ID, 9999999999999, 1)

	body, _ := json.Marshal(map[string]any{"fireMode": "auto", "autoNext": true})
	req := httptest.NewRequest(http.MethodPut, "/api/admin/settings", bytes.NewReader(body))
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: rawTok})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	gs, _ := st.GetGlobalSettings(context.Background())
	if !gs.AutoNext {
		t.Fatal("expected autoNext=true when roundNumber omitted")
	}

	// Reject unknown oper endpoint on job create.
	badJob, _ := json.Marshal(map[string]any{
		"name": "bad",
		"targets": []map[string]any{
			{"classId": "c1", "endpoint": "evilOper", "courseName": "X"},
		},
	})
	req2 := httptest.NewRequest(http.MethodPost, "/api/jobs", bytes.NewReader(badJob))
	req2.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: rawTok})
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid endpoint, got %d", rec2.Code)
	}
}

func TestUnknownRouteReturns404JSON(t *testing.T) {
	srv, _, _, _ := newTestServer()
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/does-not-exist", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	_ = store.JobDraft
}

func TestJwxtCheckTransientOutageDoesNotExpireSession(t *testing.T) {
	srv, st, _, _ := newTestServer()
	u, _, _ := st.EnrollOrGetUser(context.Background(), "u1", "U1", "user", "", false, false, 1)
	tok := "u1-tok"
	_ = st.CreateSession(context.Background(), auth.HashSessionToken(tok), u.ID, 9999999999999, 1)
	enc, _ := srv.vault.Encrypt("live-ck")
	_ = st.UpsertJwxtAccount(context.Background(), store.JwxtAccount{
		UserID: u.ID, StudentNo: "u1", SessionCookieCiphertext: enc, Status: store.JwxtActive, UpdatedAt: 1,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/jwxt/check", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: tok})
	rec := httptest.NewRecorder()
	// jwxt client points to 127.0.0.1:9 (connection refused -> transient outage).
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on transient outage, got %d: %s", rec.Code, rec.Body.String())
	}
	acc, _ := st.GetJwxtAccount(context.Background(), u.ID)
	if acc.Status != store.JwxtActive {
		t.Fatalf("transient outage must keep status active, got %s", acc.Status)
	}
}

func TestOutboxPoisonDropAndAtomicCatalogSync(t *testing.T) {
	st := memory.New()
	arch := archive.NewMemory()
	ctx := context.Background()
	_ = st.EnqueueOutbox(ctx, "seat_observation", []byte(`{invalid-json`), 1)
	_ = st.EnqueueOutbox(ctx, "seat_observation", []byte(`{"userId":"u1","classId":"c1","seats":3,"observedAt":10}`), 1)
	w := archive.NewOutboxWorker(st, arch)
	w.FlushOnce(ctx, 10)
	// Poison dropped, healthy delivered cleanly.
	obs, _ := arch.ListSeatObservations(ctx, "c1", 10)
	if len(obs) != 1 || obs[0].Seats != 3 {
		t.Fatalf("expected 1 healthy observation after poison drop, got %+v", obs)
	}
	// Duplicate insert with same OutboxID is idempotent.
	_ = arch.InsertSeatObservation(ctx, obs[0])
	obs2, _ := arch.ListSeatObservations(ctx, "c1", 10)
	if len(obs2) != 1 {
		t.Fatalf("expected idempotent observation count 1, got %d", len(obs2))
	}
	// Atomic catalog sync does not clobber concurrent schedule update.
	_, _ = st.SaveGlobalSettings(ctx, store.GlobalSettings{RoundNumber: 4, FireMode: "manual", FireAt: 123456}, 10)
	_ = st.UpdateCatalogSyncedAt(ctx, 999999)
	gs, _ := st.GetGlobalSettings(ctx)
	if gs.FireAt != 123456 || gs.CatalogSyncedAt != 999999 {
		t.Fatalf("atomic catalog sync clobbered settings: %+v", gs)
	}
}
