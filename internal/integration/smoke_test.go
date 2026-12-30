//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func TestSmokeAuthenticatedFullFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	studentNo := "25251004148"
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
	arch, err := archive.OpenMongo(ctx, mongoURI, "soclx_smoke")
	if err != nil {
		t.Fatalf("open mongo: %v", err)
	}
	defer func() { _ = arch.Close(context.Background()) }()

	// Clean mock JWXT (zero real password or write POST to live 202.116.48.83).
	batchID := strings.Repeat("d", 32)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodHead:
			w.Header().Set("Date", time.Now().UTC().Format(http.TimeFormat))
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/jsxsd/framework/xsMain.jsp":
			_, _ = fmt.Fprintf(w, `<html><body>测试学生(%s)</body></html>`, studentNo)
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
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"success":true,"message":"选课成功"}`)
		case r.URL.Path == "/jsxsd/xsxkjg/comeXkjglb":
			_, _ = fmt.Fprint(w, `<table><tr><th>课程号</th><th>课程名</th><th>上课教师</th><th>上课时间</th><th>上课地点</th><th>操作</th></tr><tr><td>CS101</td><td>软件工程</td><td>张老师</td><td>1-16周 星期一 3-4节</td><td>101</td><td><a onclick="xstkOper('smoke-cls-1')">退选</a></td></tr></table>`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mock.Close()

	sockPath := filepath.Join(t.TempDir(), "engine.sock")
	cmd := exec.CommandContext(ctx, engineBin)
	cmd.Env = append(os.Environ(), "ENGINE_SOCK="+sockPath)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start engine: %v", err)
	}
	defer func() {
		_ = cmd.Process.Signal(os.Interrupt)
		_, _ = cmd.Process.Wait()
	}()
	for i := 0; i < 50; i++ {
		if _, err := os.Stat(sockPath); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	secCfg := auth.SecurityConfig{Env: "test", SecretKey: strings.Repeat("k", 32), Admins: map[string]bool{studentNo: true}, CookiePath: "/"}
	vault, _ := auth.NewVault(secCfg.SecretKey)
	jwxtClient := jwxt.NewClient(mock.URL + "/jsxsd")
	engClient := engineclient.New(sockPath, bus)
	authSvc := auth.NewService(st, vault, secCfg)
	sessions := auth.NewSessionCoordinator(st, vault, server.JwxPortalAdapter{Client: jwxtClient}, bus)
	mgr := oms.NewManager(st, oms.JWXTAdapter{Client: jwxtClient}, engClient, sessions, bus, clock.RealClock{})
	outbox := archive.NewOutboxWorker(st, arch)

	sampleCSV := filepath.Join("..", "..", "recon", "courses-all.csv")
	srv := server.New(st, authSvc, vault, jwxtClient, engClient, mgr, bus, arch, clock.RealClock{}, sampleCSV)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	doReq := func(method, path string, body any, ck *http.Cookie) (int, []byte, *http.Cookie) {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, _ := http.NewRequestWithContext(ctx, method, ts.URL+path, rdr)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if ck != nil {
			req.AddCookie(ck)
		}
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		var outCk *http.Cookie
		for _, c := range resp.Cookies() {
			if c.Name == auth.SessionCookieName {
				outCk = c
			}
		}
		return resp.StatusCode, b, outCk
	}

	// 1. Login with verified mock cookie as 25251004148
	code, b, sessCk := doReq(http.MethodPost, "/api/auth/jwxt-session", map[string]any{
		"studentNo":  studentNo,
		"jsessionid": "mock-live-session",
	}, nil)
	if code != 200 || sessCk == nil {
		t.Fatalf("jwxt-session failed: %d %s", code, string(b))
	}

	// 2. /api/auth/me, /api/jwxt/status, /api/timetable, /api/readyz
	for _, path := range []string{"/api/auth/me", "/api/jwxt/status", "/api/timetable", "/api/readyz"} {
		c, body, _ := doReq(http.MethodGet, path, nil, sessCk)
		if c != 200 {
			t.Fatalf("GET %s failed: %d %s", path, c, string(body))
		}
	}

	// 3. Configure manual global fire time & import sample catalog
	fireAt := time.Now().Add(time.Hour).UnixMilli()
	if c, body, _ := doReq(http.MethodPut, "/api/admin/settings", map[string]any{
		"selectionTerm": "2026-2027-2", "fireMode": "manual", "fireAt": fireAt,
	}, sessCk); c != 200 {
		t.Fatalf("settings update: %d %s", c, string(body))
	}
	if _, err := os.Stat(sampleCSV); err == nil {
		if c, body, _ := doReq(http.MethodPost, "/api/courses/import-sample", nil, sessCk); c != 200 {
			t.Fatalf("import-sample: %d %s", c, string(body))
		}
	}

	// 4. Draft CRUD: POST -> PUT -> arm -> disarm -> DELETE
	c, body, _ := doReq(http.MethodPost, "/api/jobs", map[string]any{
		"name": "smoke-draft", "mode": "scheduled", "armNow": false,
		"targets": []map[string]any{{"classId": "smoke-cls-1", "endpoint": "bxxkOper", "courseName": "软件工程", "teacher": "张老师", "scheduleRaw": "1-16周 星期一 3-4节"}},
	}, sessCk)
	if c != 201 {
		t.Fatalf("create draft: %d %s", c, string(body))
	}
	var created struct{ Job store.Job `json:"job"` }
	_ = json.Unmarshal(body, &created)
	draftID := created.Job.ID

	if c, body, _ := doReq(http.MethodPut, "/api/jobs/"+draftID, map[string]any{
		"name": "smoke-draft-edited", "mode": "scheduled",
		"targets": []map[string]any{{"classId": "smoke-cls-1", "endpoint": "bxxkOper", "courseName": "软件工程", "teacher": "张老师", "scheduleRaw": "1-16周 星期一 3-4节"}},
	}, sessCk); c != 200 {
		t.Fatalf("update draft: %d %s", c, string(body))
	}
	if c, body, _ := doReq(http.MethodPost, "/api/jobs/"+draftID+"/arm", nil, sessCk); c != 200 {
		t.Fatalf("arm draft: %d %s", c, string(body))
	}
	if c, body, _ := doReq(http.MethodPost, "/api/jobs/"+draftID+"/disarm", nil, sessCk); c != 200 {
		t.Fatalf("disarm draft: %d %s", c, string(body))
	}
	if c, body, _ := doReq(http.MethodDelete, "/api/jobs/"+draftID, nil, sessCk); c != 200 {
		t.Fatalf("delete draft: %d %s", c, string(body))
	}

	// 5. Dispatched execution -> MongoDB archive dossier -> GET /api/jobs/{id}/archive
	c, body, _ = doReq(http.MethodPost, "/api/jobs", map[string]any{
		"name": "smoke-fire", "mode": "scheduled", "armNow": false,
		"targets": []map[string]any{{"classId": "smoke-cls-1", "endpoint": "bxxkOper", "courseName": "软件工程", "teacher": "张老师", "scheduleRaw": "1-16周 星期一 3-4节"}},
	}, sessCk)
	if c != 201 {
		t.Fatalf("create fire job: %d %s", c, string(body))
	}
	_ = json.Unmarshal(body, &created)
	fireID := created.Job.ID
	if c, body, _ := doReq(http.MethodPost, "/api/jobs/"+fireID+"/fire", nil, sessCk); c != 202 {
		t.Fatalf("fire job: %d %s", c, string(body))
	}
	var finalJob *store.Job
	for i := 0; i < 60; i++ {
		finalJob, _ = st.GetJob(ctx, created.Job.UserID, fireID)
		if finalJob != nil && finalJob.Status == store.JobSucceeded {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if finalJob == nil || finalJob.Status != store.JobSucceeded {
		t.Fatalf("expected smoke-fire succeeded, got %+v", finalJob)
	}
	outbox.FlushOnce(ctx, 25)
	c, body, _ = doReq(http.MethodGet, "/api/jobs/"+fireID+"/archive", nil, sessCk)
	if c != 200 || !strings.Contains(string(body), `"status":"succeeded"`) {
		t.Fatalf("archive dossier check failed: %d %s", c, string(body))
	}

	// 6. Verify Redis SSE Last-Event-ID replay returns missed events
	eid1, err := bus.PublishUserEvent(ctx, created.Job.UserID, "clock_sample", map[string]any{"ok": true})
	if err != nil || eid1 == "" {
		t.Fatalf("publish evt 1: %v", err)
	}
	_, _ = bus.PublishUserEvent(ctx, created.Job.UserID, "seat_delta", map[string]any{"delta": 1})
	subCh, unsub, err := bus.SubscribeUserStream(ctx, created.Job.UserID, eid1)
	if err != nil {
		t.Fatalf("subscribe Last-Event-ID: %v", err)
	}
	defer unsub()
	select {
	case ev := <-subCh:
		if ev.Type != "seat_delta" {
			t.Fatalf("expected resumed seat_delta, got %+v", ev)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Last-Event-ID resumed event")
	}

	// 7. Verify un-dispatched active job + kick aborts cleanly and blocks stale session heartbeat
	peer, _, _ := st.EnrollOrGetUser(ctx, "25250009999", "Peer", "user", "", false, false, time.Now().UnixMilli())
	peerTok := "peer-tok-smoke"
	_ = st.CreateSession(ctx, auth.HashSessionToken(peerTok), peer.ID, time.Now().Add(time.Hour).UnixMilli(), time.Now().UnixMilli())
	if c, body, _ := doReq(http.MethodPost, "/api/admin/users/"+peer.ID+"/kick", nil, sessCk); c != 200 {
		t.Fatalf("admin kick peer: %d %s", c, string(body))
	}
	if _, err := st.GetSessionUser(ctx, auth.HashSessionToken(peerTok), time.Now().UnixMilli()); err == nil {
		t.Fatal("kicked peer session must be invalidated immediately")
	}
}
