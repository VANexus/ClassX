package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"socl-x/internal/auth"
	"socl-x/internal/engineclient"
	"socl-x/internal/jwxt"
	"socl-x/internal/oms"
	"socl-x/internal/store"
	"socl-x/internal/telemetry"
)

func TestFullSimulationE2E(t *testing.T) {
	t.Setenv("NON_ADMIN_DELAY_MS", "0")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 1. Start realistic Mock JWXT server matching recon/PROTOCOL.md
	session := rand.Text()
	initialRound, nextRound := strings.Repeat("a", 32), strings.Repeat("b", 32)
	var (
		blocked, rotated, personalWindow atomic.Bool
		firstPOST, serverSkew            atomic.Int64
		operHits                         atomic.Int32
		contextInitialized               atomic.Bool
		sessionExpired                   atomic.Bool
		watchSeats                       atomic.Int32
		openAtUnixMs                     atomic.Int64
		personalVisibleAt                atomic.Int64
		fourthAt, fourthPost, fourthSeen atomic.Int64
		fourthAccepted                   atomic.Int64
		fourthAttempts                   atomic.Int32
		missingPersonalLists             atomic.Int32
		submitMu                         sync.Mutex
		submitCalls                      = map[string]int{}
	)
	watchSeats.Store(0)
	openAtUnixMs.Store(time.Now().Add(900 * time.Millisecond).UnixMilli())

	fourthDelay := 650 * time.Millisecond
	if os.Getenv("SOCL_SIMULATE_LATE_ROUND") == "1" {
		fourthDelay = 64 * time.Second
	} else if os.Getenv("SOCL_SIMULATE_PRELOCK") == "1" {
		fourthDelay = -1500 * time.Millisecond
	} else if os.Getenv("SOCL_SIMULATE_ON_TIME") == "1" {
		fourthDelay = 0
	}
	mockJWXT := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		round := initialRound
		if rotated.Load() {
			round = nextRound
		}
		if strings.HasPrefix(path, "/jsxsd/xsxk") {
			ck, err := r.Cookie("JSESSIONID")
			if err != nil || ck.Value != session {
				t.Error("missing or changed mock session")
				w.WriteHeader(401)
				return
			}
		}
		switch {
		case r.Method == http.MethodHead && (path == "/jsxsd" || path == "/jsxsd/" || path == "/"):
			w.Header().Set("Date", time.Now().Add(time.Duration(serverSkew.Load())*time.Millisecond).UTC().Format(http.TimeFormat))
			w.WriteHeader(http.StatusOK)

		case path == "/jsxsd/verifycode.servlet":
			http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: session, Path: "/"})
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte{0xFF, 0xD8, 0xFF, 0xE0})

		case path == "/jsxsd/xk/LoginToXkLdap":
			_ = r.ParseForm()
			if r.FormValue("RANDOMCODE") != "A1B2" {
				_, _ = w.Write([]byte("验证码错误"))
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: session, Path: "/"})
			w.Header().Set("Location", "/jsxsd/framework/xsMain.jsp")
			w.WriteHeader(http.StatusFound)

		case path == "/jsxsd/xsxkjg/comeXkjglb":
			if r.Method != "GET" {
				t.Error("result verification must be read only")
			}
			fmt.Fprint(w, `<table><tr><th>课程名</th><th>课程号</th><th>上课时间</th></tr><tr><td>模拟课程</td><td>mock</td><td>周三</td><td><a onclick="xstkOper('fourth-class')">退课</a></td></tr></table>`)
		case path == "/jsxsd/xsxk/xklc_list":
			if when := fourthAt.Load(); when > 0 {
				begin := time.UnixMilli(when).In(time.FixedZone("CST", 8*3600))
				fmt.Fprint(w, "<table><tr><th>学年学期</th><th>选课名称</th><th>选课开始时间</th><th>选课结束时间</th></tr>")
				if now := time.Now().UnixMilli(); now >= when+fourthDelay.Milliseconds() {
					fourthSeen.CompareAndSwap(0, now)
					fmt.Fprintf(w, `<tr><td>%s</td><td>第四轮选课</td><td>%s</td><td>%s</td><td><a href="xsxk_index?jx0502zbid=%s">进入选课</a></td></tr>`, jwxt.SelectionTerm, begin.Format("2006-01-02 15:04:05"), begin.Add(time.Hour).Format("2006-01-02 15:04:05"), round)
				}
				fmt.Fprint(w, "</table>")
				return
			}
			if personalWindow.Load() {
				if time.Now().UnixMilli() < personalVisibleAt.Load() {
					missingPersonalLists.Add(1)
					fmt.Fprint(w, "<table><tr><th>学年学期</th><th>选课名称</th><th>选课开始时间</th><th>选课结束时间</th></tr></table>")
					return
				}
				now := time.Now().In(time.FixedZone("CST", 8*3600))
				fmt.Fprintf(w, `<table><tr><th>学年学期</th><th>选课名称</th><th>选课开始时间</th><th>选课结束时间</th></tr><tr><td>%s</td><td>第三轮选课</td><td>%s</td><td>%s</td><td><a href="/jsxsd/xsxk/xsxk_index?jx0502zbid=%s">进入选课</a></td></tr></table>`, jwxt.SelectionTerm, now.Add(-time.Hour).Format("2006-01-02 15:04"), now.Add(time.Hour).Format("2006-01-02 15:04"), round)
				return
			}
			fmt.Fprintf(w, `<a href="/jsxsd/xsxk/xsxk_index?jx0502zbid=%s">进入选课</a>`, round)
		case path == "/jsxsd/xsxk/xsxk_index":
			if r.URL.Query().Get("jx0502zbid") != round {
				w.WriteHeader(403)
				return
			}
			if blocked.Load() {
				fmt.Fprint(w, "当前未开放选课")
				return
			}
			contextInitialized.Store(true)
			fmt.Fprint(w, `<a href="/jsxsd/xsxkjg/comeXkjglb">选课结果查看及退选</a>`)
		case path == "/jsxsd/xsxk/xklc_view":
			if r.URL.Query().Get("jx0502zbid") != round {
				w.WriteHeader(403)
				return
			}
			fmt.Fprint(w, "选课控制：只可选课")
		case path == "/jsxsd/xsxkkc/checkXq" || path == "/jsxsd/xsxkkc/checkXscj":
			if !contextInitialized.Load() || r.Header.Get("X-Requested-With") != "XMLHttpRequest" || r.URL.Query().Get("jx0404id") == "" {
				w.WriteHeader(400)
				return
			}
			if strings.HasSuffix(path, "checkXscj") && r.URL.Query().Get("jx0404id") == "202620272006185" {
				fmt.Fprint(w, `{"status":"2"}`)
				return
			}
			fmt.Fprint(w, `{"status":0}`)

		case strings.HasPrefix(path, "/jsxsd/xsxkkc/xsxkBxxk"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"sEcho":"1","iTotalRecords":1,"aaData":[{"kch":"21140112","kcmc":"数理统计","xf":"2","skls":"刘娟,","sksj":"1-16周 星期三 7-8节","skdd":"励学楼101","xxrs":"100","syrs":"12","ctsm":"","jx0404id":"202620272003075"}]}`))

		case strings.HasPrefix(path, "/jsxsd/xsxkkc/xsxkGgxxkxk"):
			w.Header().Set("Content-Type", "application/json")
			syrs := "0"
			if watchSeats.Load() > 0 {
				syrs = "1"
			}
			_, _ = w.Write([]byte(`{"sEcho":"1","iTotalRecords":1,"aaData":[{"kch":"99001","kcmc":"体质健康教育","xf":"1","skls":"王建国,","sksj":"9-16周 星期一 5-6节","skdd":"操场","xxrs":"60","syrs":"` + syrs + `","ctsm":"","jx0404id":"202620272007646"}]}`))

		case strings.HasPrefix(path, "/jsxsd/xsxkkc/xsxk"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"sEcho":"1","iTotalRecords":0,"aaData":[]}`))

		case strings.HasSuffix(path, "bxxkOper") || strings.HasSuffix(path, "ggxxkxkOper"):
			if personalWindow.Load() && time.Now().UnixMilli() < personalVisibleAt.Load() {
				t.Error("submitted before the personal round was visible")
			}
			operHits.Add(1)
			firstPOST.CompareAndSwap(0, time.Now().UnixMilli())
			if !contextInitialized.Load() || r.Method != "POST" || r.URL.RawQuery != "" || r.Header.Get("X-Requested-With") != "XMLHttpRequest" ||
				!strings.HasSuffix(r.Referer(), "/jsxsd/xsxk/xsxk_index?jx0502zbid="+round) || r.Header.Get("Origin") != "http://"+r.Host ||
				!strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || r.ParseForm() != nil {
				t.Error("invalid Oper request")
				w.WriteHeader(400)
				return
			}
			classID := r.PostForm.Get("jx0404id")
			if classID == "fourth-class" {
				fourthPost.CompareAndSwap(0, time.Now().UnixMilli())
				fourthAttempts.Add(1)
			}
			wantType := "1"
			if classID == "202620272006185" {
				wantType = "2"
			}
			if classID == "" || len(r.PostForm) != 4 || !r.PostForm.Has("xkzy") || !r.PostForm.Has("trjf") || r.PostForm.Get("xkzy") != "" || r.PostForm.Get("trjf") != "" || r.PostForm.Get("cxxdlx") != wantType {
				t.Error("invalid Oper fields")
				w.WriteHeader(400)
				return
			}
			submitMu.Lock()
			submitCalls[classID]++
			submitMu.Unlock()

			if sessionExpired.Load() {
				_, _ = w.Write([]byte("请先登录系统"))
				return
			}
			if time.Now().UnixMilli() < openAtUnixMs.Load() {
				_, _ = w.Write([]byte(`{"success":false,"message":"未到选课时间"}`))
				return
			}
			if classID == "fourth-class" && !fourthAccepted.CompareAndSwap(0, time.Now().UnixMilli()) {
				t.Error("submitted again after fourth-round acceptance")
			}
			switch classID {
			case "202620272006196":
				_, _ = w.Write([]byte(`{"success":false,"message":"人数已满"}`))
			default:
				_, _ = w.Write([]byte(`{"success":true,"message":"选课成功"}`))
			}

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockJWXT.Close()

	// 2. Start real compiled Rust socl-engine on a temp Unix Domain Socket
	engineBin := filepath.Join("..", "..", "engine", "target", "release", "socl-engine")
	if dir := os.Getenv("CARGO_TARGET_DIR"); dir != "" && filepath.IsAbs(dir) {
		engineBin = filepath.Join(dir, "release", "socl-engine")
	}
	if _, err := os.Stat(engineBin); err != nil {
		t.Fatalf("release engine binary missing at %s: %v", engineBin, err)
	}
	sockPath := filepath.Join(t.TempDir(), "socl-engine.sock")
	engCmd := exec.CommandContext(ctx, engineBin)
	engCmd.Env = append(os.Environ(), "ENGINE_SOCK="+sockPath)
	if err := engCmd.Start(); err != nil {
		t.Fatalf("start socl-engine: %v", err)
	}
	defer func() {
		_ = engCmd.Process.Kill()
		_, _ = engCmd.Process.Wait()
	}()

	engClient := engineclient.New(sockPath)
	ready := false
	for range 40 {
		if h, err := engClient.Health(ctx); err == nil && h.OK {
			ready = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		t.Fatal("socl-engine did not become healthy on UDS")
	}

	// 3. Wire real Go Control Plane + SQLite WAL + OMS
	st, err := store.Open(filepath.Join(t.TempDir(), "sim.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()

	vault := auth.NewVault(rand.Text())
	authSvc := auth.NewService(st, false)
	hub := telemetry.NewHub()
	jwxtClient := jwxt.NewClient(mockJWXT.URL + "/jsxsd")
	omsMgr := oms.NewManager(st, vault, jwxtClient, engClient, hub)
	go omsMgr.Run(ctx)

	srv := New(st, authSvc, vault, jwxtClient, engClient, omsMgr, hub, "http://127.0.0.1:3000", filepath.Join("..", "..", "recon", "courses-all.csv"))
	apiSrv := httptest.NewServer(srv.Handler())
	defer apiSrv.Close()

	jar, _ := cookiejar.New(nil)
	httpClient := &http.Client{Jar: jar, Timeout: 10 * time.Second}

	doJSON := func(method, path string, body any) (int, map[string]any) {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, apiSrv.URL+path, rdr)
		req.Header.Set("Content-Type", "application/json")
		resp, err := httpClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s error: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	// 4. SaaS register (using admin username so sync/import-sample admin routes work in E2E)
	code, _ := doJSON(http.MethodPost, "/api/auth/register", map[string]string{
		"username": "25251004148",
		"password": rand.Text(),
	})
	if code != http.StatusCreated {
		t.Fatalf("register expected 201, got %d", code)
	}

	// 5. JWXT captcha + login + selection context check
	capResp, err := httpClient.Get(apiSrv.URL + "/api/jwxt/captcha")
	if err != nil || capResp.StatusCode != http.StatusOK {
		t.Fatalf("captcha fetch failed: %v", err)
	}
	_ = capResp.Body.Close()

	code, _ = doJSON(http.MethodPost, "/api/jwxt/login", map[string]string{
		"studentNo": "20240001",
		"password":  rand.Text(),
		"captcha":   "A1B2",
	})
	if code != http.StatusOK {
		t.Fatalf("jwxt login expected 200, got %d", code)
	}
	if contextInitialized.Load() {
		t.Fatal("login unexpectedly selected a round")
	}

	// 6. Live sync (verifies xf as string) + offline CSV import + conflict detection
	code, syncRes := doJSON(http.MethodPost, "/api/courses/sync", nil)
	if code != http.StatusOK || syncRes["count"].(float64) < 2 {
		t.Fatalf("course sync failed: code=%d res=%+v", code, syncRes)
	}
	if !contextInitialized.Load() {
		t.Fatal("sync did not enter a round")
	}
	code, impRes := doJSON(http.MethodPost, "/api/courses/import-sample", nil)
	if code != http.StatusOK || impRes["count"].(float64) < 600 {
		t.Fatalf("import sample failed: code=%d res=%+v", code, impRes)
	}

	// 7. Clock calibration accuracy check (no -500ms HTTP Date truncation bias)
	if c, _ := doJSON(http.MethodPost, "/api/engine/calibrate", map[string]any{"targetUrl": "http://invalid.invalid"}); c != http.StatusBadRequest {
		t.Fatal("accepted arbitrary calibration target")
	}
	code, calRes := doJSON(http.MethodPost, "/api/engine/calibrate", map[string]any{"samples": 8})
	if code != http.StatusOK {
		t.Fatalf("calibrate failed: code=%d res=%+v", code, calRes)
	}
	offsetMs := calRes["server_offset_ms"].(float64)
	if math.Abs(offsetMs) > 250 {
		t.Fatalf("expected |server_offset_ms| <= 250ms, got %.1fms", offsetMs)
	}

	// 8. Start SSE listener
	var sseMu sync.Mutex
	sseTypes := map[string]int{}
	sseReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, apiSrv.URL+"/api/stream", nil)
	sseResp, err := httpClient.Do(sseReq)
	if err != nil {
		t.Fatalf("sse connect: %v", err)
	}
	defer sseResp.Body.Close()
	go func() {
		sc := bufio.NewScanner(sseResp.Body)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			var evt struct {
				Type string `json:"type"`
			}
			if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &evt) == nil {
				sseMu.Lock()
				sseTypes[evt.Type]++
				sseMu.Unlock()
			}
		}
	}()

	// 9. Scenario A: Scheduled speculative fire + full fallback + idempotency
	// A known skew exercises manual calibration through the Go-to-Rust handoff.
	serverSkew.Store(1000)
	code, calRes = doJSON(http.MethodPost, "/api/engine/calibrate", map[string]any{"samples": 6})
	if code != 200 || math.Abs(calRes["server_offset_ms"].(float64)-1000) > 100 {
		t.Fatal("incorrect positive clock offset")
	}
	rotated.Store(true)
	contextInitialized.Store(false)
	localFire := time.Now().Add(1400 * time.Millisecond).UnixMilli()
	fireAt := localFire + serverSkew.Load()
	openAtUnixMs.Store(localFire + 200)
	doJSON(http.MethodPut, "/api/admin/settings", map[string]any{
		"fireAt":              fireAt,
		"leadMs":              40,
		"waveIntervalMs":      35,
		"maxWaves":            25,
		"maxConcurrentGroups": 2,
	})
	code, jobRes := doJSON(http.MethodPost, "/api/jobs", map[string]any{
		"name":                "E2E Scheduled Job",
		"mode":                "scheduled",
		"fireAt":              fireAt,
		"leadMs":              40,
		"waveIntervalMs":      35,
		"maxWaves":            25,
		"maxConcurrentGroups": 2,
		"armNow":              true,
		"targets": []map[string]any{
			{"groupKey": "stats", "priority": 1, "classId": "202620272003075", "endpoint": "bxxkOper", "courseName": "数理统计"},
			{"groupKey": "english", "priority": 2, "classId": "202620272006196", "endpoint": "bxxkOper", "courseName": "职场英语"},
			{"groupKey": "english", "priority": 3, "classId": "202620272006185", "endpoint": "bxxkOper", "courseName": "职场英语"},
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("create scheduled job failed: code=%d res=%+v", code, jobRes)
	}
	schedJobID := jobRes["job"].(map[string]any)["id"].(string)

	waitJobStatus := func(jobID, want string, timeout time.Duration) {
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			_, res := doJSON(http.MethodGet, "/api/jobs/"+jobID, nil)
			if job, ok := res["job"].(map[string]any); ok {
				if job["status"] == want {
					return
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		_, res := doJSON(http.MethodGet, "/api/jobs/"+jobID, nil)
		t.Fatalf("job %s did not reach %s in %v (last=%+v)", jobID, want, timeout, res)
	}
	waitJobStatus(schedJobID, "succeeded", 8*time.Second)
	if delta := firstPOST.Load() - localFire; delta < -160 || delta > 150 {
		t.Fatalf("first POST offset from mock opening reference: %dms", delta)
	}
	t.Logf("clock offset %.1fms, first POST relative to scheduled server time %dms (configured lead 40ms)", calRes["server_offset_ms"], firstPOST.Load()-localFire)
	serverSkew.Store(0)

	_, attRes := doJSON(http.MethodGet, "/api/jobs/"+schedJobID+"/attempts", nil)
	attempts := attRes["attempts"].([]any)
	var sawNotOpen, sawFull, sawFilledFallback bool
	for _, raw := range attempts {
		a := raw.(map[string]any)
		switch a["outcome"] {
		case "not_open_yet":
			sawNotOpen = true
		case "full":
			sawFull = true
		case "filled":
			if a["classId"] == "202620272006185" {
				sawFilledFallback = true
			}
		}
	}
	if !sawNotOpen || !sawFull || !sawFilledFallback {
		t.Fatalf("expected not_open_yet=%v full=%v filledFallback=%v (attempts=%d)", sawNotOpen, sawFull, sawFilledFallback, len(attempts))
	}

	// 10. Scenario B: Order-Book Watch (余量捡漏)
	openAtUnixMs.Store(time.Now().Add(-time.Second).UnixMilli())
	code, watchRes := doJSON(http.MethodPost, "/api/jobs", map[string]any{
		"name":            "E2E Watch Job",
		"mode":            "watch",
		"watchIntervalMs": 1000,
		"armNow":          true,
		"targets": []map[string]any{
			{"groupKey": "pe", "priority": 1, "classId": "202620272007646", "endpoint": "ggxxkxkOper", "courseName": "体质健康教育"},
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("create watch job failed: %d", code)
	}
	watchJobID := watchRes["job"].(map[string]any)["id"].(string)
	time.Sleep(1800 * time.Millisecond)
	watchSeats.Store(1)
	waitJobStatus(watchJobID, "succeeded", 6*time.Second)

	// 11. Scenario C: Circuit Breaker on Session Expiry
	sessionExpired.Store(true)
	code, cbRes := doJSON(http.MethodPost, "/api/jobs", map[string]any{
		"name":   "E2E Circuit Breaker Job",
		"mode":   "scheduled",
		"fireAt": time.Now().Add(time.Hour).UnixMilli(),
		"armNow": false,
		"targets": []map[string]any{
			{"groupKey": "cb", "priority": 1, "classId": "202620272003075", "endpoint": "bxxkOper", "courseName": "数理统计"},
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("create cb job failed: %d", code)
	}
	cbJobID := cbRes["job"].(map[string]any)["id"].(string)
	doJSON(http.MethodPost, "/api/jobs/"+cbJobID+"/fire", nil)
	waitJobStatus(cbJobID, "failed", 5*time.Second)

	// An unavailable round must fail before the engine receives any operation.
	sessionExpired.Store(false)
	blocked.Store(true)
	before := operHits.Load()
	code, blockedRes := doJSON(http.MethodPost, "/api/jobs", map[string]any{
		"name": "closed round", "mode": "scheduled", "armNow": false,
		"targets": []map[string]any{{"groupKey": "blocked", "classId": "mock", "endpoint": "xxxkOper"}},
	})
	if code != http.StatusCreated {
		t.Fatalf("blocked job creation: %d", code)
	}
	blockedID := blockedRes["job"].(map[string]any)["id"].(string)
	doJSON(http.MethodPost, "/api/jobs/"+blockedID+"/fire", nil)
	waitJobStatus(blockedID, "failed", 3*time.Second)
	if operHits.Load() != before {
		t.Fatal("Oper received without a valid round")
	}

	// A student with a personal third-round schedule can run while global
	// fourth-round settings remain pending. Use the mock school only.
	blocked.Store(false)
	student := store.User{ID: "student", Username: "student", Role: "user"}
	if err := st.CreateUser(ctx, student); err != nil {
		t.Fatal(err)
	}
	cipher, err := vault.Encrypt(session)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertJwxtAccount(ctx, store.JwxtAccount{UserID: student.ID, StudentNo: student.Username, SessionCookieCiphertext: cipher, Status: "active"}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateJob(ctx, store.Job{ID: "personal", UserID: student.ID, Mode: "scheduled", Status: "draft", MaxWaves: 1, WaveIntervalMs: 35, MaxConcurrentGroups: 1}, []store.JobTarget{{ID: "personal-class", ClassID: "test-class", Endpoint: "bxxkOper", GroupKey: "stats"}}); err != nil {
		t.Fatal(err)
	}
	personalAt := time.Now().Add(2200 * time.Millisecond).UnixMilli()
	personalVisibleAt.Store(personalAt + 650)
	personalWindow.Store(true)
	if err := st.ArmPersonalJob(ctx, student.ID, "personal", "test-class", "personal schedule", 3, personalAt); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveGlobalSettings(ctx, store.GlobalSettings{FireMode: "auto"}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(8 * time.Second)
	for {
		job, err := st.GetJob(ctx, student.ID, "personal")
		if err != nil {
			t.Fatal(err)
		}
		if job.Status == "succeeded" {
			break
		}
		if time.Now().After(deadline) || job.Status == "failed" {
			t.Fatalf("personal job status %s, reason %s", job.Status, job.LastError)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if operHits.Load() != before+1 {
		t.Fatal("unexpected number of personal submissions")
	}
	if missingPersonalLists.Load() < 2 {
		t.Fatal("delayed round was not exercised")
	}
	if gs, e := st.GetGlobalSettings(ctx); e != nil || gs.FireMode != "auto" || gs.FireAt != 0 {
		t.Fatal("personal retry changed the global schedule")
	}
	// Repeat with the global auto schedule, a delayed fourth-round entry,
	// an immediate-action collision, and exact-class read-only reconciliation.
	personalWindow.Store(false)
	// An earlier scenario intentionally moved the mock school clock by 1s.
	// Refresh the cached sample before comparing POST against wall time.
	if code, _ := doJSON(http.MethodPost, "/api/engine/calibrate", map[string]any{"samples": 22}); code != http.StatusOK {
		t.Fatal("fourth calibration failed")
	}
	when := time.Now().Add(4800 * time.Millisecond).Truncate(time.Second).UnixMilli()
	fourthAt.Store(when)
	openAtUnixMs.Store(when)
	if err := st.SaveGlobalSettings(ctx, store.GlobalSettings{FireMode: "auto", RoundNumber: 4, FireAt: when, LeadMs: 20, WaveIntervalMs: 35, MaxConcurrentGroups: 2, MaxWaves: 12}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateJob(ctx, store.Job{ID: "fourth", UserID: student.ID, Mode: "scheduled", Status: "armed", FireAt: when, LeadMs: 20, WaveIntervalMs: 35, MaxWaves: 12, MaxConcurrentGroups: 2}, []store.JobTarget{{ID: "fourth-target", ClassID: "fourth-class", Endpoint: "bxxkOper", GroupKey: "one"}}); err != nil {
		t.Fatal(err)
	}
	if omsMgr.FireNow(ctx, student.ID, "fourth") == nil {
		t.Fatal("manual action stole schedule")
	}
	deadline = time.Now().Add(9*time.Second + max(0, fourthDelay))
	seen := map[string]bool{}
	stages := map[string]int64{}
	for !seen["confirmed"] && time.Now().Before(deadline) {
		data, e := st.JobEvents(ctx, student.ID, "fourth")
		if e != nil {
			t.Fatal(e)
		}
		for _, event := range data {
			if event.Source != "scheduled" || strings.Contains(event.Detail, session) {
				t.Fatal("unexpected source or sensitive audit")
			}
			seen[event.Stage] = true
			stages[event.Stage] = event.AtMS - when
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, stage := range []string{"started", "login", "clock", "batch_check", "batch_ready", "candidate", "dispatch", "wave_fired", "attempt_result", "job_finished", "confirmed"} {
		if !seen[stage] {
			t.Fatalf("missing stage %s, got %v", stage, seen)
		}
	}
	if omsMgr.FireNow(ctx, student.ID, "fourth") == nil {
		t.Fatal("allowed completed job replay")
	}
	if other, _ := st.JobEvents(ctx, "unrelated", "fourth"); len(other) > 0 {
		t.Fatal("cross-user audit exposure")
	}
	arrival := fourthPost.Load() - when
	seenAt := fourthSeen.Load() - when
	delay := arrival - fourthDelay.Milliseconds()
	t.Logf("fourth (ms vs schedule): published=%d detected=%d eligible=%d dispatch=%d warmed=%d POST=%d; discovery wait=%d ms, detection to POST=%d ms",
		fourthDelay.Milliseconds(), seenAt, stages["candidate"], stages["dispatch"], stages["warmup_ready"], arrival, seenAt-fourthDelay.Milliseconds(), arrival-seenAt)
	accepted := fourthAccepted.Load() - when
	t.Logf("fourth: first POST T%+dms, accepted T%+dms, attempts=%d, lead=20ms, wave interval=35ms", arrival, accepted, fourthAttempts.Load())
	if operHits.Load() != before+1+fourthAttempts.Load() || fourthSeen.Load() == 0 || delay < 0 || accepted < 0 || fourthAttempts.Load() < 1 || (fourthDelay >= 0 && fourthAttempts.Load() != 1) {
		t.Fatal("fourth-round submission must follow a visible entry and stop on acceptance")
	}
	if fourthDelay < 0 {
		if !seen["warmup_ready"] || stages["dispatch"] > -500 || stages["warmup_ready"] >= 0 || math.Abs(float64(arrival)) > 80 || accepted > 80 {
			t.Fatal("fourth round not prepared in time or outside 80ms of schedule")
		}
	} else if delay > 1500 {
		t.Fatalf("wrong fourth-round submission, delay=%d", delay)
	}
	sseMu.Lock()
	defer sseMu.Unlock()
	if sseTypes["circuit_tripped"] == 0 || sseTypes["group_completed"] == 0 || sseTypes["job_finished"] == 0 {
		t.Fatalf("missing expected SSE events: %+v", sseTypes)
	}
	t.Logf("Full simulation E2E passed! offset=%.1fms sse=%+v", offsetMs, sseTypes)
}

func TestAdminReusableInviteCodes(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "admin.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()

	vault := auth.NewVault("test-secret")
	authSvc := auth.NewService(st, true) // INVITE_REQUIRED = true
	hub := telemetry.NewHub()
	jwxtClient := jwxt.NewClient("http://127.0.0.1:1/jsxsd")
	engClient := engineclient.New(filepath.Join(t.TempDir(), "unused.sock"))
	omsMgr := oms.NewManager(st, vault, jwxtClient, engClient, hub)
	srv := New(st, authSvc, vault, jwxtClient, engClient, omsMgr, hub, "http://127.0.0.1:3000", "")
	apiSrv := httptest.NewServer(srv.Handler())
	defer apiSrv.Close()

	newClient := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar, Timeout: 5 * time.Second}
	}
	doJSON := func(c *http.Client, method, path string, body any) (int, map[string]any) {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, apiSrv.URL+path, rdr)
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	// Admin 25251004148 registers without invite code and becomes admin
	adminClient := newClient()
	code, res := doJSON(adminClient, http.MethodPost, "/api/auth/register", map[string]string{
		"username":    "25251004148",
		"displayName": "管理员",
		"password":    "adminpassword",
	})
	if code != http.StatusCreated {
		t.Fatalf("admin register failed: code=%d res=%+v", code, res)
	}
	if res["user"].(map[string]any)["role"] != "admin" {
		t.Fatalf("expected role=admin, got %+v", res["user"])
	}

	// Admin issues a reusable invite code valid for 24h (maxUses=0 => unlimited)
	code, invRes := doJSON(adminClient, http.MethodPost, "/api/admin/invites", map[string]any{
		"code":           "GDUFE2026",
		"maxUses":        0,
		"expiresInHours": 24,
		"note":           "reusable test",
	})
	if code != http.StatusCreated {
		t.Fatalf("create invite failed: code=%d res=%+v", code, invRes)
	}

	// Two different users register with the exact same invite code
	u1 := newClient()
	if c, _ := doJSON(u1, http.MethodPost, "/api/auth/register", map[string]string{
		"username": "student1", "displayName": "张三", "password": "password1", "inviteCode": "GDUFE2026",
	}); c != http.StatusCreated {
		t.Fatalf("student1 register with reusable code failed: %d", c)
	}
	u2 := newClient()
	if c, _ := doJSON(u2, http.MethodPost, "/api/auth/register", map[string]string{
		"username": "student2", "displayName": "李四", "password": "password2", "inviteCode": "GDUFE2026",
	}); c != http.StatusCreated {
		t.Fatalf("student2 register with reusable code failed: %d", c)
	}

	// Even stale clients supplying a timestamp cannot arm a pending schedule.
	pendingJob := map[string]any{"mode": "scheduled", "armNow": true, "fireAt": time.Now().Add(time.Hour).UnixMilli(), "targets": []map[string]any{{"classId": "pending"}}}
	for _, client := range []*http.Client{u1, adminClient} {
		if code, _ := doJSON(client, http.MethodPost, "/api/jobs", pendingJob); code != http.StatusConflict {
			t.Fatal("armed without a confirmed global time")
		}
	}
	pendingJob["armNow"] = false
	code, pendingRes := doJSON(u1, http.MethodPost, "/api/jobs", pendingJob)
	if code != http.StatusCreated {
		t.Fatal("could not save pending draft")
	}
	draft := pendingRes["job"].(map[string]any)
	if draft["fireAt"] != float64(0) || draft["status"] != "draft" {
		t.Fatal("wrong pending state")
	}
	for _, action := range []string{"arm", "fire"} {
		if c, _ := doJSON(u1, http.MethodPost, "/api/jobs/"+draft["id"].(string)+"/"+action, nil); c < 400 {
			t.Fatal("pending draft submitted")
		}
	}

	// Admin priority ordering: same fireAt, admin job comes first
	sameFire := time.Now().Add(time.Hour).UnixMilli()
	if code, _ := doJSON(adminClient, http.MethodPut, "/api/admin/settings", map[string]any{"fireMode": "manual", "fireAt": sameFire}); code != 200 {
		t.Fatal("set global time")
	}
	doJSON(u1, http.MethodPost, "/api/jobs", map[string]any{
		"name": "student job", "mode": "scheduled", "fireAt": sameFire, "armNow": true,
		"targets": []map[string]any{{"groupKey": "g1", "classId": "c1", "endpoint": "bxxkOper", "courseName": "课1"}},
	})
	doJSON(adminClient, http.MethodPost, "/api/jobs", map[string]any{
		"name": "admin job", "mode": "scheduled", "fireAt": sameFire, "armNow": true,
		"targets": []map[string]any{{"groupKey": "g1", "classId": "c1", "endpoint": "bxxkOper", "courseName": "课1"}},
	})
	armed, err := st.ListArmedJobs(ctx)
	if err != nil || len(armed) != 2 || armed[0].UserRole != "admin" {
		t.Fatalf("expected admin job first in armed queue, got %+v (err=%v)", armed, err)
	}

	// Admin sees display names & kicks student1
	c, usersRes := doJSON(adminClient, http.MethodGet, "/api/admin/users", nil)
	if c != http.StatusOK {
		t.Fatalf("admin list users failed: %d", c)
	}
	var student1ID string
	for _, raw := range usersRes["users"].([]any) {
		m := raw.(map[string]any)
		if m["username"] == "student1" {
			if m["displayName"] != "张三" {
				t.Fatalf("expected displayName=张三, got %+v", m)
			}
			student1ID = m["id"].(string)
		}
	}
	if student1ID == "" {
		t.Fatal("student1 not found in admin user list")
	}
	if c, _ := doJSON(adminClient, http.MethodPost, "/api/admin/users/"+student1ID+"/kick", nil); c != http.StatusOK {
		t.Fatalf("kick student1 failed: %d", c)
	}
	// Kicked user's active session is invalid and re-login is rejected
	if c, _ := doJSON(u1, http.MethodGet, "/api/auth/me", nil); c != http.StatusUnauthorized {
		t.Fatalf("expected kicked session 401, got %d", c)
	}
	if c, _ := doJSON(newClient(), http.MethodPost, "/api/auth/login", map[string]string{
		"username": "student1", "password": "password1",
	}); c != http.StatusUnauthorized {
		t.Fatalf("expected kicked user login 401, got %d", c)
	}

	// Normal user gets 403 on admin endpoint
	if c, _ := doJSON(u2, http.MethodGet, "/api/admin/invites", nil); c != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin, got %d", c)
	}

	// Expired code is rejected
	if err := st.CreateInviteCode(ctx, store.InviteCode{
		Code:      "EXPIRED1",
		MaxUses:   0,
		ExpiresAt: time.Now().Add(-time.Minute).UnixMilli(),
		CreatedBy: "25251004148",
	}); err != nil {
		t.Fatalf("seed expired invite: %v", err)
	}
	u3 := newClient()
	if c, _ := doJSON(u3, http.MethodPost, "/api/auth/register", map[string]string{
		"username": "student3", "password": "password3", "inviteCode": "EXPIRED1",
	}); c != http.StatusBadRequest {
		t.Fatalf("expected expired invite to fail with 400, got %d", c)
	}
}
