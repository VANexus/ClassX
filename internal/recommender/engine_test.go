package recommender

import (
	"context"
	"testing"

	"socl-x/internal/curriculum"
	"socl-x/internal/jwxt"
	"socl-x/internal/reputation"
	"socl-x/internal/schedule"
	"socl-x/internal/store"
)

func TestGeneratePlansConstraintsAndBackups(t *testing.T) {
	ctx := context.Background()
	repCipher, _ := reputation.NewCipher("recommender-test-key-0123456789ab")
	repSvc := reputation.NewService(reputation.NewMemoryStore(), repCipher)
	s50 := 5.0
	s15 := 1.5
	_, _ = repSvc.ImportEntriesDirect(ctx, []reputation.EntryPayload{
		{CourseName: "AI伦理", TeacherName: "陆万俭", Score: &s50, StatsSummary: "25评"},
		{CourseName: "雷课", TeacherName: "某师", Score: &s15, StatsSummary: "10评"},
	}, false, reputation.Actor{ID: "t", Name: "t"})

	enrolled := []jwxt.EnrolledCourse{
		{ClassID: "E1", CourseCode: "M1", CourseName: "数理统计", ScheduleRaw: "1-16周 星期三 7-8节", CreditsNum: 3},
	}
	catalog := []store.Course{
		// Early morning should be skipped
		{ClassID: "C_EARLY", Endpoint: "ggxxkxkOper", CourseCode: "G1", CourseName: "早八通识", Teacher: "王", ScheduleRaw: "1-16周 星期一 1-2节", Campus: "佛山校区", CreditsNum: 2, Seats: 10},
		// Conflicts with enrolled
		{ClassID: "C_CONF", Endpoint: "ggxxkxkOper", CourseCode: "G2", CourseName: "冲突课", Teacher: "李", ScheduleRaw: "1-16周 星期三 7-8节", Campus: "佛山校区", CreditsNum: 2, Seats: 10},
		// Blacklisted should be avoided
		{ClassID: "C_BLACK", Endpoint: "ggxxkxkOper", CourseCode: "G3", CourseName: "雷课", Teacher: "某师", ScheduleRaw: "1-16周 星期二 5-6节", Campus: "佛山校区", CreditsNum: 2, Seats: 20},
		// Good red-list art course + backup section
		{ClassID: "C_AI1", Endpoint: "ggxxkxkOper", CourseCode: "G4", CourseName: "AI伦理", Teacher: "陆万俭", ScheduleRaw: "1-16周 星期四 5-6节", Campus: "佛山校区", Module: "文学与艺术", CreditsNum: 2, Seats: 5},
		{ClassID: "C_AI2", Endpoint: "ggxxkxkOper", CourseCode: "G4", CourseName: "AI伦理", Teacher: "陆万俭", ScheduleRaw: "1-16周 星期五 7-8节", Campus: "佛山校区", Module: "文学与艺术", CreditsNum: 2, Seats: 8},
		// Overdue required course
		{ClassID: "C_PROB", Endpoint: "bxxkOper", CourseCode: "C001", CourseName: "概率论", Teacher: "柴啸龙", ScheduleRaw: "1-16周 星期二 3-4节", Campus: "佛山校区", CreditsNum: 4, Seats: 12},
	}
	diag := &curriculum.Diagnostic{
		HasPlan: true,
		Courses: []curriculum.DiagnosedCourse{
			{CourseCode: "C001", CourseName: "概率论", Status: curriculum.StatusOverdue, Credits: 4},
		},
		SubModuleGaps: []curriculum.SubModuleGap{
			{ParentCategory: "通识选修课", Module: "文学与艺术", MinCredits: 2, Gap: 2, Satisfied: false},
		},
	}

	plans := Generate(Request{
		TargetCredits:  6,
		Campus:         "佛山校区",
		NoEarlyMorning: true,
		AvoidBlack:     true,
		PreferCompact:  true,
	}, catalog, enrolled, diag, repSvc)

	if len(plans) == 0 {
		t.Fatalf("expected at least 1 plan")
	}
	p := plans[0]
	if p.TotalCredits != 6 {
		t.Fatalf("expected 6 credits (概率论4 + AI伦理2), got %v (%+v)", p.TotalCredits, p.Items)
	}
	items := []schedule.Item{{ID: "E1", Name: "数理统计", ScheduleRaw: enrolled[0].ScheduleRaw}}
	foundBackup := false
	for _, it := range p.Items {
		if it.ClassID == "C_EARLY" || it.ClassID == "C_CONF" || it.ClassID == "C_BLACK" {
			t.Fatalf("constraint violated: selected %s", it.ClassID)
		}
		if it.CourseCode == "G4" && len(it.Backups) == 1 && (it.Backups[0].ClassID == "C_AI1" || it.Backups[0].ClassID == "C_AI2") {
			foundBackup = true
		}
		items = append(items, schedule.Item{ID: it.ClassID, Name: it.CourseName, ScheduleRaw: it.ScheduleRaw})
	}
	if !foundBackup {
		t.Fatalf("expected backup section C_AI2 attached to G4, got %+v", p.Items)
	}
	if conflicts := schedule.DetectConflicts(items); len(conflicts) > 0 {
		t.Fatalf("expected zero schedule conflicts, got %+v", conflicts)
	}
}
