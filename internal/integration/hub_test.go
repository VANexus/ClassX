//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"socl-x/internal/archive"
	"socl-x/internal/curriculum"
	"socl-x/internal/jwxt"
	"socl-x/internal/realtime"
	"socl-x/internal/recommender"
	"socl-x/internal/reputation"
	"socl-x/internal/store"
	"socl-x/internal/store/pg"
)

type stubCurriculumPortal struct {
	planCalls int
	progCalls int
	plan      *jwxt.ParsedCurriculumPlan
	prog      *jwxt.ParsedAcademicProgress
	rawProg   []byte
}

func (s *stubCurriculumPortal) FetchCurriculumPlan(_ context.Context, _ string) (*jwxt.ParsedCurriculumPlan, []byte, error) {
	s.planCalls++
	return s.plan, []byte("<html>plan-integration-v1</html>"), nil
}

func (s *stubCurriculumPortal) FetchAcademicProgress(_ context.Context, _, _ string) (*jwxt.ParsedAcademicProgress, []byte, error) {
	s.progCalls++
	return s.prog, s.rawProg, nil
}

func TestHubReputationVaultAndCurriculumLiveThreeTier(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	pgDSN := envOr("TEST_POSTGRES_DSN", "postgres://soclx:testpassword@127.0.0.1:15432/soclx_test?sslmode=disable")
	redisAddr := envOr("TEST_REDIS_ADDR", "127.0.0.1:16379")
	mongoURI := envOr("TEST_MONGO_URI", "mongodb://127.0.0.1:17017/soclx_test")

	st, err := pg.Open(ctx, pgDSN)
	if err != nil {
		t.Fatalf("open pg 18: %v", err)
	}
	defer st.Close()

	bus, err := realtime.NewRedis(ctx, redisAddr, "")
	if err != nil {
		t.Fatalf("open redis 8: %v", err)
	}
	defer func() { _ = bus.Close() }()

	arch, err := archive.OpenMongo(ctx, mongoURI, "soclx_hub_it")
	if err != nil {
		t.Fatalf("open mongo 8: %v", err)
	}
	defer func() { _ = arch.Close(context.Background()) }()

	// 1. Encrypted Reputation Vault on real MongoDB 8
	repCipher, err := reputation.NewCipher("integration-reputation-master-key-0123456789")
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	repStore, err := reputation.NewMongoStore(ctx, arch.DB())
	if err != nil {
		t.Fatalf("reputation.NewMongoStore: %v", err)
	}
	repSvc := reputation.NewService(repStore, repCipher)
	actor := reputation.Actor{ID: "it-admin", Name: "it-admin"}

	xlsxPath := filepath.Join("..", "..", "docs", "广东财经大学选课口碑合并总榜（小红书+广财选课通，1360条）.xlsx")
	if raw, readErr := os.ReadFile(xlsxPath); readErr == nil {
		entries, _, parseErr := reputation.ParseExcelBytes(raw)
		if parseErr != nil {
			t.Fatalf("ParseExcelBytes: %v", parseErr)
		}
		res, impErr := repSvc.ImportEntriesDirect(ctx, entries, false, actor)
		if impErr != nil {
			t.Fatalf("ImportEntriesDirect: %v", impErr)
		}
		if res.Added < 1300 {
			t.Fatalf("expected >=1300 encrypted entries imported, got %+v", res)
		}
		t.Logf("MongoDB 8 imported %d encrypted reputation entries", res.Added)
	} else {
		s50 := 5.0
		if _, err := repSvc.ImportEntriesDirect(ctx, []reputation.EntryPayload{
			{CourseName: "人工智能的哲学基础与伦理", TeacherName: "陆万俭", Score: &s50, Reasons: "发红包"},
		}, false, actor); err != nil {
			t.Fatalf("fallback import: %v", err)
		}
	}

	// Verify ZERO plaintext in raw MongoDB BSON document
	var rawDoc bson.M
	if err := arch.DB().Collection("reputation_entries").FindOne(ctx, bson.M{}).Decode(&rawDoc); err != nil {
		t.Fatalf("FindOne raw reputation_entries: %v", err)
	}
	rawJSON, _ := json.Marshal(rawDoc)
	rawStr := string(rawJSON)
	for _, leak := range []string{"陆万俭", "人工智能的哲学基础与伦理", "发红包", "欧阳珊", "章志华"} {
		if strings.Contains(rawStr, leak) {
			t.Fatalf("SECURITY FAILURE: raw MongoDB document leaked plaintext %q", leak)
		}
	}

	// Manual edit protection & encrypted backup round-trip
	badge := repSvc.MatchCourse("人工智能的哲学基础与伦理", "陆万俭")
	if badge.MatchLevel != reputation.MatchExact || badge.Tier != reputation.TierRed {
		t.Fatalf("expected exact red badge, got %+v", badge)
	}
	encBackup, err := repSvc.AdminExportBackup(ctx, actor)
	if err != nil {
		t.Fatalf("AdminExportBackup: %v", err)
	}
	if strings.Contains(string(encBackup), "陆万俭") {
		t.Fatalf("encrypted backup leaked plaintext")
	}

	// 2. PG 18 Academic Prefs + Mongo 8 Curriculum Template/Snapshot + Redis 8 Cooldown
	u, _, err := st.EnrollOrGetUser(ctx, "25251009999", "IT测试学生", "user", "", false, false, time.Now().UnixMilli())
	if err != nil {
		t.Fatalf("EnrollOrGetUser: %v", err)
	}
	prefs := store.AcademicPrefs{
		UserID:         u.ID,
		Campus:         "佛山校区",
		TargetCredits:  6,
		NoEarlyMorning: true,
		AvoidBlack:     true,
		PreferCompact:  true,
		Strategy:       recommender.StrategyGapFirst,
		UpdatedAt:      time.Now().UnixMilli(),
	}
	if err := st.UpsertAcademicPrefs(ctx, prefs); err != nil {
		t.Fatalf("UpsertAcademicPrefs PG 18: %v", err)
	}
	gotPrefs, err := st.GetAcademicPrefs(ctx, u.ID)
	if err != nil || gotPrefs == nil || gotPrefs.Campus != "佛山校区" {
		t.Fatalf("GetAcademicPrefs mismatch: %+v err=%v", gotPrefs, err)
	}

	curStore, err := curriculum.NewMongoStore(ctx, arch.DB())
	if err != nil {
		t.Fatalf("curriculum.NewMongoStore: %v", err)
	}
	portal := &stubCurriculumPortal{
		plan: &jwxt.ParsedCurriculumPlan{
			PlanTitle:       "应用统计学 2025版",
			TotalRequired:   155,
			CategoryTargets: map[string]float64{"通识选修课": 10},
			SubModuleRules:  []jwxt.ModuleConstraint{{ParentCategory: "通识选修课", Module: "文学与艺术", MinCredits: 2}},
			Courses: []jwxt.PlanCourse{
				{Category: "学科基础课", Nature: "必修", CourseCode: "C001", CourseName: "概率论", Credits: 4, SuggestedSemesters: []int{3}},
			},
		},
		prog:    &jwxt.ParsedAcademicProgress{EarnedTotal: 61.5, Sections: []jwxt.ProgressSection{{Title: "通识课选修", EarnedCredits: 4}}},
		rawProg: []byte("it-prog-v1"),
	}
	curSvc := curriculum.NewService(curStore, bus, portal, "")
	now := time.Now().UnixMilli()
	d1, err := curSvc.GetDiagnostic(ctx, u.ID, "25251009999", "CK", "2026-2027-2", nil, nil, gotPrefs, true, false, now)
	if err != nil || !d1.HasPlan || len(d1.Snapshots) != 1 {
		t.Fatalf("GetDiagnostic 1 failed: %+v err=%v", d1, err)
	}
	// First forceRefresh succeeds; second immediately hits Redis 8 10-min cooldown.
	portal.rawProg = []byte("it-prog-v2")
	portal.prog.EarnedTotal = 65.5
	d2, err := curSvc.GetDiagnostic(ctx, u.ID, "25251009999", "CK", "2026-2027-2", nil, nil, gotPrefs, true, true, now+1000)
	if err != nil || len(d2.Snapshots) != 2 {
		t.Fatalf("expected 2 immutable snapshots, got %+v err=%v", d2, err)
	}
	if _, err := curSvc.GetDiagnostic(ctx, u.ID, "25251009999", "CK", "2026-2027-2", nil, nil, gotPrefs, true, true, now+2000); !errors.Is(err, curriculum.ErrCooldownActive) {
		t.Fatalf("expected Redis cooldown ErrCooldownActive, got %v", err)
	}

	// 3. Recommender end-to-end with real encrypted repSvc + curriculum diag
	plans := recommender.Generate(recommender.Request{
		TargetCredits:  6,
		Campus:         "佛山校区",
		NoEarlyMorning: true,
		AvoidBlack:     true,
	}, []store.Course{
		{ClassID: "R1", Endpoint: "bxxkOper", CourseCode: "C001", CourseName: "概率论", Teacher: "柴啸龙", ScheduleRaw: "1-16周 星期二 3-4节", Campus: "佛山校区", CreditsNum: 4, Seats: 10},
		{ClassID: "R2", Endpoint: "ggxxkxkOper", CourseCode: "G1", CourseName: "人工智能的哲学基础与伦理", Teacher: "陆万俭", ScheduleRaw: "1-16周 星期四 5-6节", Campus: "佛山校区", Module: "文学与艺术", CreditsNum: 2, Seats: 5},
	}, nil, d2, repSvc)
	if len(plans) == 0 || plans[0].TotalCredits != 6 {
		t.Fatalf("expected 6-credit recommended plan, got %+v", plans)
	}
}
