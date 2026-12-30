package jwxt

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestParseCurriculumHTMLFromRecon(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "recon", "pages", "pyfazd_query-live.html"))
	if err != nil {
		t.Skipf("recon pyfazd html missing: %v", err)
	}
	plan, err := ParseCurriculumHTML(raw)
	if err != nil {
		t.Fatalf("ParseCurriculumHTML: %v", err)
	}
	if plan.PlanTitle != "应用统计学 2025版" {
		t.Fatalf("unexpected plan title: %q", plan.PlanTitle)
	}
	if plan.TotalRequired != 155 {
		t.Fatalf("expected total required 155, got %v", plan.TotalRequired)
	}
	if plan.CategoryTargets["通识必修课"] != 45 || plan.CategoryTargets["通识选修课"] != 10 {
		t.Fatalf("unexpected category targets: %+v", plan.CategoryTargets)
	}
	foundArt := false
	for _, r := range plan.SubModuleRules {
		if r.Module == "文学与艺术" && r.MinCredits == 2 {
			foundArt = true
		}
	}
	if !foundArt {
		t.Fatalf("expected 文学与艺术 >= 2 rule, got %+v", plan.SubModuleRules)
	}
	if len(plan.Courses) < 60 {
		t.Fatalf("expected >=60 plan courses, got %d", len(plan.Courses))
	}
	if plan.Courses[0].Category == "" || plan.Courses[0].Module == "" {
		t.Fatalf("expected rowspan inheritance on course 0, got %+v", plan.Courses[0])
	}
	// Ensure a later row inherited category/module cleanly.
	if plan.Courses[1].Category != plan.Courses[0].Category {
		t.Fatalf("expected course 1 to inherit category %q, got %q", plan.Courses[0].Category, plan.Courses[1].Category)
	}
}

func TestParseAcademicProgressTablesFromRecon(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "recon", "api", "xyjdcx-live.json"))
	if err != nil {
		t.Skipf("recon xyjdcx json missing: %v", err)
	}
	var payload struct {
		Tables [][][]string `json:"tables"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	prog, err := ParseAcademicProgressTables(payload.Tables)
	if err != nil {
		t.Fatalf("ParseAcademicProgressTables: %v", err)
	}
	if len(prog.Sections) < 5 {
		t.Fatalf("expected >=5 sections, got %d", len(prog.Sections))
	}
	if prog.EarnedTotal < 50 {
		t.Fatalf("expected earned total >50, got %v", prog.EarnedTotal)
	}
	if prog.PassedByCode["16440902"] != 2 {
		t.Fatalf("expected Volleyball 16440902 earned=2, got %v", prog.PassedByCode["16440902"])
	}
}
