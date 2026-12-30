package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"socl-x/internal/auth"
	"socl-x/internal/clock"
	"socl-x/internal/reputation"
	"socl-x/internal/store"
	"socl-x/internal/store/memory"
)

func newTestAdminServer(t *testing.T) (*Server, *memory.Store, *auth.Service, string, string, string) {
	t.Helper()
	st := memory.New()
	secret := strings.Repeat("s", 32)
	vault, err := auth.NewVault(secret)
	if err != nil {
		t.Fatalf("vault: %v", err)
	}
	cfg := auth.SecurityConfig{
		Env:            "test",
		SecretKey:      secret,
		Admins:         map[string]bool{"bootadmin": true},
		InviteRequired: true,
		CookiePath:     "/",
	}
	authSvc := auth.NewService(st, vault, cfg)
	clk := clock.NewFakeClock(time.Now())
	srv := New(st, authSvc, vault, nil, nil, nil, nil, nil, clk, "")

	cipher, err := reputation.NewCipher(secret)
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	repSvc := reputation.NewService(reputation.NewMemoryStore(), cipher)
	srv.SetReputation(repSvc)

	ctx := context.Background()
	now := clk.NowUnixMs()
	admin, _, err := st.EnrollOrGetUser(ctx, "bootadmin", "主管理", "user", "", true, true, now)
	if err != nil {
		t.Fatalf("enroll admin: %v", err)
	}
	// Pre-create one invite for student enrollment
	_ = st.CreateInviteCode(ctx, store.InviteCode{Code: "SEED1", MaxUses: 5, CreatedAt: now})
	stu, _, err := st.EnrollOrGetUser(ctx, "stu001", "学生甲", "user", "SEED1", true, false, now)
	if err != nil {
		t.Fatalf("enroll student: %v", err)
	}
	adminTok := "tok-admin-1"
	stuTok := "tok-stu-1"
	_ = st.CreateSession(ctx, auth.HashSessionToken(adminTok), admin.ID, now+3600_000, now)
	_ = st.CreateSession(ctx, auth.HashSessionToken(stuTok), stu.ID, now+3600_000, now)
	return srv, st, authSvc, admin.ID, adminTok, stuTok
}

func doJSONReq(h http.Handler, method, path, tok string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if tok != "" {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: tok})
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestAdminMaintenanceBarrierAndDispatchPause(t *testing.T) {
	srv, st, _, _, adminTok, stuTok := newTestAdminServer(t)
	h := srv.Handler()
	ctx := context.Background()
	now := srv.clk.NowUnixMs()

	// Enable maintenance mode + dispatch pause + max armed jobs = 1
	rr := doJSONReq(h, http.MethodPut, "/api/admin/settings", adminTok, map[string]any{
		"maintenanceMode":     true,
		"dispatchPaused":      true,
		"maxArmedJobsPerUser": 1,
		"reason":              "演练维护模式",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("admin settings update failed: %d %s", rr.Code, rr.Body.String())
	}

	// Student write blocked with 503
	rr = doJSONReq(h, http.MethodPost, "/api/jobs", stuTok, map[string]any{
		"name":    "测试任务",
		"mode":    "watch",
		"targets": []map[string]any{{"classId": "C1", "endpoint": "bxxkOper", "courseName": "高等数学"}},
	})
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 under maintenanceMode, got %d: %s", rr.Code, rr.Body.String())
	}

	// Student read still allowed
	rr = doJSONReq(h, http.MethodGet, "/api/jobs", stuTok, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 for student GET under maintenanceMode, got %d", rr.Code)
	}

	// Turn off maintenance mode, keep dispatch paused
	rr = doJSONReq(h, http.MethodPut, "/api/admin/settings", adminTok, map[string]any{
		"maintenanceMode": false,
		"dispatchPaused":  true,
		"reason":          "恢复写入但保持熔断",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("admin turn off maintenance failed: %d", rr.Code)
	}

	// Student can now create & arm 1st watch job
	rr = doJSONReq(h, http.MethodPost, "/api/jobs", stuTok, map[string]any{
		"name":    "任务1",
		"mode":    "watch",
		"armNow":  true,
		"targets": []map[string]any{{"classId": "C1", "endpoint": "bxxkOper", "courseName": "高等数学"}},
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201 for 1st armed job, got %d: %s", rr.Code, rr.Body.String())
	}

	// 2nd armed job exceeds maxArmedJobsPerUser=1
	rr = doJSONReq(h, http.MethodPost, "/api/jobs", stuTok, map[string]any{
		"name":    "任务2",
		"mode":    "watch",
		"armNow":  true,
		"targets": []map[string]any{{"classId": "C2", "endpoint": "bxxkOper", "courseName": "线性代数"}},
	})
	if rr.Code != http.StatusConflict {
		t.Fatalf("expected 409 for exceeding maxArmedJobsPerUser, got %d: %s", rr.Code, rr.Body.String())
	}

	// Batch disarm all
	rr = doJSONReq(h, http.MethodPost, "/api/admin/jobs/disarm-all", adminTok, map[string]any{
		"reason": "演练一键撤防",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("disarm-all failed: %d %s", rr.Code, rr.Body.String())
	}
	armed, _ := st.ListArmedJobs(ctx)
	if len(armed) != 0 {
		t.Fatalf("expected 0 armed jobs after disarm-all, got %d", len(armed))
	}

	// Ensure admin audit log recorded mutations
	logs, total, err := st.ListAdminAudit(ctx, store.AdminAuditFilter{Limit: 20})
	if err != nil || total < 3 || len(logs) < 3 {
		t.Fatalf("expected >= 3 audit logs, got total=%d len=%d err=%v", total, len(logs), err)
	}
	_ = now
}

func TestAdminRoleGuardsInvitesAndReputationZeroPlaintextAudit(t *testing.T) {
	srv, st, _, adminID, adminTok, _ := newTestAdminServer(t)
	h := srv.Handler()
	ctx := context.Background()

	stu, err := st.GetUserByUsername(ctx, "stu001")
	if err != nil {
		t.Fatalf("lookup stu001: %v", err)
	}

	// Self-demote rejected
	rr := doJSONReq(h, http.MethodPost, "/api/admin/users/"+adminID+"/role", adminTok, map[string]any{
		"role":   "user",
		"reason": "test self demote",
	})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on self-demote, got %d: %s", rr.Code, rr.Body.String())
	}

	// Promote student to admin, then demote back
	rr = doJSONReq(h, http.MethodPost, "/api/admin/users/"+stu.ID+"/role", adminTok, map[string]any{
		"role":   "admin",
		"reason": "临时协助值守",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("promote failed: %d %s", rr.Code, rr.Body.String())
	}
	rr = doJSONReq(h, http.MethodPost, "/api/admin/users/"+stu.ID+"/role", adminTok, map[string]any{
		"role":   "user",
		"reason": "值守结束恢复",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("demote failed: %d %s", rr.Code, rr.Body.String())
	}

	// Batch invite creation
	rr = doJSONReq(h, http.MethodPost, "/api/admin/invites", adminTok, map[string]any{
		"count":          3,
		"maxUses":        2,
		"expiresInHours": 24,
		"note":           "宿舍批次",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("batch invites failed: %d %s", rr.Code, rr.Body.String())
	}
	var invRes struct {
		Invites []store.InviteCode `json:"invites"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &invRes)
	if len(invRes.Invites) != 3 {
		t.Fatalf("expected 3 invites, got %d", len(invRes.Invites))
	}

	// Reputation create + batch hide + gap report + zero plaintext in unified audit
	_ = st.ReplaceGlobalCourses(ctx, []store.Course{
		{ClassID: "CL1", CourseName: "高等数学A", Teacher: "秘密老师甲", Campus: "佛山", Endpoint: "bxxkOper"},
		{ClassID: "CL2", CourseName: "未收录课程", Teacher: "未知教师", Campus: "广州", Endpoint: "bxxkOper"},
	}, srv.clk.NowUnixMs())
	score := 4.8
	rr = doJSONReq(h, http.MethodPost, "/api/admin/reputation", adminTok, map[string]any{
		"courseName":  "高等数学A",
		"teacherName": "秘密老师甲",
		"score":       score,
		"campus":      "佛山",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create reputation failed: %d %s", rr.Code, rr.Body.String())
	}
	var repRes struct {
		Item struct {
			EntryID string `json:"entryId"`
		} `json:"item"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &repRes)

	rr = doJSONReq(h, http.MethodGet, "/api/admin/reputation/gaps", adminTok, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("gaps failed: %d %s", rr.Code, rr.Body.String())
	}

	rr = doJSONReq(h, http.MethodPost, "/api/admin/reputation/batch", adminTok, map[string]any{
		"ids":    []string{repRes.Item.EntryID},
		"action": "hide",
		"reason": "批量核验隐藏",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("batch hide failed: %d %s", rr.Code, rr.Body.String())
	}

	rr = doJSONReq(h, http.MethodGet, "/api/admin/overview", adminTok, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("overview failed: %d %s", rr.Code, rr.Body.String())
	}

	rr = doJSONReq(h, http.MethodGet, "/api/admin/audit", adminTok, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("audit failed: %d %s", rr.Code, rr.Body.String())
	}
	auditBody := rr.Body.String()
	if strings.Contains(auditBody, "秘密老师甲") || strings.Contains(auditBody, "高等数学A") {
		t.Fatalf("SECURITY FAILURE: plaintext reputation leaked into admin_audit_logs: %s", auditBody)
	}
}
