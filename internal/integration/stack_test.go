//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"socl-x/internal/archive"
	"socl-x/internal/auth"
	"socl-x/internal/clock"
	"socl-x/internal/engineclient"
	"socl-x/internal/jwxt"
	"socl-x/internal/oms"
	"socl-x/internal/realtime"
	"socl-x/internal/server"
	"socl-x/internal/store"
	"socl-x/internal/store/pg"
)

func envOr(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}

func TestFullThreeTierStackE2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	pgDSN := envOr("TEST_POSTGRES_DSN", "postgres://soclx:testpassword@127.0.0.1:15432/soclx_test?sslmode=disable")
	redisAddr := envOr("TEST_REDIS_ADDR", "127.0.0.1:16379")
	mongoURI := envOr("TEST_MONGO_URI", "mongodb://127.0.0.1:17017/soclx_test")
	engineBin := envOr("TEST_ENGINE_BIN", "/mnt/rec/.cargo-target-socl-x/release/socl-engine")

	st, err := pg.Open(ctx, pgDSN)
	if err != nil {
		t.Fatalf("open pg: %v", err)
	}
	defer st.Close()

	bus, err := realtime.NewRedis(ctx, redisAddr, "")
	if err != nil {
		t.Fatalf("open redis: %v", err)
	}
	defer func() { _ = bus.Close() }()

	arch, err := archive.OpenMongo(ctx, mongoURI, "soclx_test")
	if err != nil {
		t.Fatalf("open mongo: %v", err)
	}
	defer func() { _ = arch.Close(context.Background()) }()

	// Start isolated mock JWXT portal.
	batchID := strings.Repeat("a", 32)
	var posts atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodHead:
			w.Header().Set("Date", time.Now().UTC().Format(http.TimeFormat))
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/jsxsd/framework/xsMain.jsp":
			_, _ = fmt.Fprint(w, `<html><body>张三(20250001)</body></html>`)
		case r.URL.Path == "/jsxsd/xsxk/xklc_list":
			_, _ = fmt.Fprintf(w, `<table><tr><th>学年学期</th><th>选课名称</th><th>选课开始时间</th><th>选课结束时间</th></tr><tr><td>2026-2027-2</td><td>第四轮选课</td><td>2026-01-01 00:00</td><td>2028-01-01 00:00</td><td><a href="/jsxsd/xsxk/xsxk_index?jx0502zbid=%s">进入</a></td></tr></table>`, batchID)
		case r.URL.Path == "/jsxsd/xsxk/xsxk_index":
			_, _ = fmt.Fprint(w, `<html><a href="/jsxsd/xsxkjg/comeXkjglb">选课结果查看及退选</a></html>`)
		case r.URL.Path == "/jsxsd/xsxk/xklc_view":
			_, _ = fmt.Fprint(w, `<html>选课控制：可选可退</html>`)
		case strings.HasPrefix(r.URL.Path, "/jsxsd/xsxkkc/check"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"success":true,"status":"0"}`)
		case r.URL.Path == "/jsxsd/xsxkkc/bxxkOper":
			posts.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"success":true,"message":"选课成功"}`)
		case r.URL.Path == "/jsxsd/xsxkjg/comeXkjglb":
			_, _ = fmt.Fprint(w, `<table><tr><th>课程号</th><th>课程名</th><th>上课教师</th><th>上课时间</th><th>上课地点</th><th>操作</th></tr><tr><td>C101</td><td>数理统计</td><td>李四</td><td>1-16周 星期一 3-4节</td><td>101</td><td><a onclick="xstkOper('cls-001')">退选</a></td></tr></table>`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mock.Close()

	// Spawn real compiled Rust socl-engine on temp UDS.
	sockPath := filepath.Join(t.TempDir(), "engine.sock")
	cmd := exec.CommandContext(ctx, engineBin)
	cmd.Env = append(os.Environ(), "ENGINE_SOCK="+sockPath)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start engine %s: %v", engineBin, err)
	}
	defer func() {
		_ = cmd.Process.Signal(os.Interrupt)
		_, _ = cmd.Process.Wait()
	}()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(sockPath); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	secCfg := auth.SecurityConfig{Env: "test", SecretKey: strings.Repeat("s", 32), Admins: map[string]bool{"20250001": true}, CookiePath: "/"}
	vault, _ := auth.NewVault(secCfg.SecretKey)
	jwxtClient := jwxt.NewClient(mock.URL + "/jsxsd")
	engClient := engineclient.New(sockPath, bus)
	authSvc := auth.NewService(st, vault, secCfg)
	sessions := auth.NewSessionCoordinator(st, vault, server.JwxPortalAdapter{Client: jwxtClient}, bus)
	mgr := oms.NewManager(st, oms.JWXTAdapter{Client: jwxtClient}, engClient, sessions, bus, clock.RealClock{})
	outbox := archive.NewOutboxWorker(st, arch)

	// Verify /v3 login identity verification + Redis kick stream disconnect + full job -> MongoDB archive.
	u, rawToken, err := authSvc.LoginWithVerifiedCookie(ctx, server.JwxPortalAdapter{Client: jwxtClient}, "20250001", "live-ck-1", "", "", time.Now().UnixMilli())
	if err != nil {
		t.Fatalf("verified login failed: %v", err)
	}
	if _, err := st.GetSessionUser(ctx, auth.HashSessionToken(rawToken), time.Now().UnixMilli()); err != nil {
		t.Fatalf("session lookup failed: %v", err)
	}

	// Open Redis Stream subscription and verify PublishKick closes it promptly.
	subCh, unsub, err := bus.SubscribeUserStream(ctx, u.ID, "")
	if err != nil {
		t.Fatalf("subscribe stream: %v", err)
	}
	defer unsub()

	fireAt := time.Now().Add(time.Hour).UnixMilli()
	if _, err := st.SaveGlobalSettings(ctx, store.GlobalSettings{
		SelectionTerm:       "2026-2027-2",
		RoundNumber:         4,
		FireMode:            "manual",
		FireAt:              fireAt,
		WaveIntervalMs:      15,
		MaxWaves:            3,
		MaxConcurrentGroups: 1,
	}, time.Now().UnixMilli()); err != nil {
		t.Fatalf("save global settings: %v", err)
	}
	jobID := "int-job-" + fmt.Sprintf("%d", time.Now().UnixNano())
	job := store.Job{ID: jobID, UserID: u.ID, Name: "IntE2E", Mode: "scheduled", Status: store.JobDraft, FireAt: fireAt, WaveIntervalMs: 15, MaxWaves: 3, MaxConcurrentGroups: 1, WatchIntervalMs: 1500}
	targets := []store.JobTarget{{ID: jobID + "-t1", GroupKey: "g1", Priority: 1, ClassID: "cls-001", Endpoint: "bxxkOper", CourseName: "数理统计", Teacher: "李四", ScheduleRaw: "1-16周 星期一 3-4节"}}
	if err := st.CreateJob(ctx, job, targets, time.Now().UnixMilli()); err != nil {
		t.Fatalf("create job: %v", err)
	}
	if err := mgr.FireNow(ctx, u.ID, jobID); err != nil {
		t.Fatalf("fire job: %v", err)
	}

	// Wait for terminal succeeded status in Postgres.
	var got *store.Job
	for i := 0; i < 60; i++ {
		got, err = st.GetJob(ctx, u.ID, jobID)
		if err == nil && (got.Status == store.JobSucceeded || got.Status == store.JobPartial || got.Status == store.JobFailed) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got == nil || got.Status != store.JobSucceeded {
		t.Fatalf("expected succeeded job, got %+v (err=%v)", got, err)
	}
	if posts.Load() != 1 {
		t.Fatalf("expected exactly 1 POST, got %d", posts.Load())
	}

	// Flush PG outbox -> verify MongoDB dossier exists!
	outbox.FlushOnce(ctx, 25)
	dossier, err := arch.GetJobDossier(ctx, u.ID, jobID)
	if err != nil || dossier == nil || dossier.Status != store.JobSucceeded {
		t.Fatalf("expected MongoDB dossier succeeded, got %+v err=%v", dossier, err)
	}

	// Verify ArchiveOrDelete archives dispatched job instead of deleting.
	action, err := st.ArchiveOrDeleteJob(ctx, u.ID, jobID, time.Now().UnixMilli())
	if err != nil || action != "archived" {
		t.Fatalf("expected archived, got %q err=%v", action, err)
	}

	// Verify Redis seat_observation pipeline works.
	obsRaw, _ := json.Marshal(archive.SeatObservation{UserID: u.ID, ClassID: "cls-001", CourseName: "数理统计", PrevSeats: 0, Seats: 2, Delta: 2, ObservedAt: time.Now().UnixMilli()})
	_ = st.EnqueueOutbox(ctx, "seat_observation", obsRaw, time.Now().UnixMilli())
	outbox.FlushOnce(ctx, 25)
	obsList, err := arch.ListSeatObservations(ctx, "cls-001", 10)
	if err != nil || len(obsList) == 0 {
		t.Fatalf("expected MongoDB seat observation, got %+v err=%v", obsList, err)
	}

	// Verify PublishKick terminates active SSE stream immediately.
	if err := bus.PublishKick(ctx, u.ID); err != nil {
		t.Fatalf("publish kick: %v", err)
	}
	select {
	case _, open := <-subCh:
		for open {
			_, open = <-subCh
		}
	case <-time.After(3 * time.Second):
		t.Fatal("expected kicked Redis SSE stream to close promptly")
	}
}
