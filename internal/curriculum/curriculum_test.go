package curriculum

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"socl-x/internal/jwxt"
	"socl-x/internal/realtime"
	"socl-x/internal/store"
)

type fakePortal struct {
	planCalls int
	progCalls int
	failProg  bool
	plan      *jwxt.ParsedCurriculumPlan
	prog      *jwxt.ParsedAcademicProgress
	rawProg   []byte
}

func (f *fakePortal) FetchCurriculumPlan(_ context.Context, _ string) (*jwxt.ParsedCurriculumPlan, []byte, error) {
	f.planCalls++
	return f.plan, []byte("<html>plan v1</html>"), nil
}

func (f *fakePortal) FetchAcademicProgress(_ context.Context, _, _ string) (*jwxt.ParsedAcademicProgress, []byte, error) {
	f.progCalls++
	if f.failProg {
		return nil, nil, errors.New("jwxt timeout")
	}
	return f.prog, f.rawProg, nil
}

func TestCurriculumCachingCooldownAndFallback(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()
	bus := realtime.NewMemory()
	fp := &fakePortal{
		plan: &jwxt.ParsedCurriculumPlan{
			PlanTitle:       "应用统计学 2025版",
			TotalRequired:   155,
			CategoryTargets: map[string]float64{"通识选修课": 10},
			SubModuleRules:  []jwxt.ModuleConstraint{{ParentCategory: "通识选修课", Module: "文学与艺术", MinCredits: 2}},
			Courses: []jwxt.PlanCourse{
				{Category: "学科基础课", Nature: "必修", CourseCode: "C001", CourseName: "概率论", Credits: 4, SuggestedSemesters: []int{3}},
				{Category: "专业课", Nature: "必修", CourseCode: "C002", CourseName: "数理统计", Credits: 3, SuggestedSemesters: []int{4}},
			},
		},
		prog: &jwxt.ParsedAcademicProgress{
			EarnedTotal:  61.5,
			PassedByCode: map[string]float64{},
			Sections:     []jwxt.ProgressSection{{Title: "通识课选修", EarnedCredits: 4}},
		},
		rawProg: []byte("prog-v1"),
	}
	svc := NewService(st, bus, fp, "")
	now := time.Now().UnixMilli()

	// 1. First access lazy-fetches both template and progress.
	d1, err := svc.GetDiagnostic(ctx, "u1", "25251004148", "CK", "2026-2027-2", nil, nil, nil, true, false, now)
	if err != nil {
		t.Fatalf("GetDiagnostic 1: %v", err)
	}
	if fp.planCalls != 1 || fp.progCalls != 1 {
		t.Fatalf("expected 1 fetch each, got plan=%d prog=%d", fp.planCalls, fp.progCalls)
	}
	if d1.InferredSemester != 4 || d1.ActiveSemester != 4 {
		t.Fatalf("expected semester 4, got inferred=%d active=%d", d1.InferredSemester, d1.ActiveSemester)
	}
	if d1.Courses[0].Status != StatusOverdue || d1.Courses[1].Status != StatusCurrentTermDue {
		t.Fatalf("unexpected statuses: %+v", d1.Courses)
	}

	// 2. Subsequent access within TTL makes ZERO JWXT calls.
	if _, err := svc.GetDiagnostic(ctx, "u1", "25251004148", "CK", "2026-2027-2", nil, nil, nil, true, false, now+1000); err != nil {
		t.Fatalf("GetDiagnostic 2: %v", err)
	}
	if fp.planCalls != 1 || fp.progCalls != 1 {
		t.Fatalf("expected cache hit with 0 extra fetches, got plan=%d prog=%d", fp.planCalls, fp.progCalls)
	}

	// 3. First forceRefresh succeeds and appends a new snapshot only when content changes.
	fp.rawProg = []byte("prog-v2")
	fp.prog.EarnedTotal = 65.5
	d3, err := svc.GetDiagnostic(ctx, "u1", "25251004148", "CK", "2026-2027-2", nil, nil, nil, true, true, now+2000)
	if err != nil {
		t.Fatalf("forceRefresh 1: %v", err)
	}
	if len(d3.Snapshots) != 2 {
		t.Fatalf("expected 2 immutable snapshots, got %d", len(d3.Snapshots))
	}

	// 4. Second forceRefresh immediately hits 10-min Redis cooldown.
	_, err = svc.GetDiagnostic(ctx, "u1", "25251004148", "CK", "2026-2027-2", nil, nil, nil, true, true, now+3000)
	if !errors.Is(err, ErrCooldownActive) {
		t.Fatalf("expected ErrCooldownActive, got %v", err)
	}

	// 5. Fallback when xyjdcx fails for a new user.
	fp.failProg = true
	dFallback, err := svc.GetDiagnostic(ctx, "u2", "25251004149", "CK2", "2026-2027-2",
		[]jwxt.EnrolledCourse{{CourseCode: "C002", CourseName: "数理统计", CreditsNum: 3}},
		[]store.Course{}, nil, true, false, now)
	if err != nil {
		t.Fatalf("fallback user: %v", err)
	}
	if dFallback.Cache.ProgressSource != SourceFallbackTimetable || dFallback.Cache.DegradedReason == "" {
		t.Fatalf("expected fallback source & degraded reason, got %+v", dFallback.Cache)
	}
	// Shared template deduplication: planCalls incremented once (content hash reused).
	tag := TagCourse(store.Course{CourseCode: "C001", CourseName: "概率论"}, dFallback)
	if tag.Kind != TagOverdue {
		t.Fatalf("expected overdue tag, got %+v", tag)
	}
}

type slowConcurrentPortal struct {
	planCalls atomic.Int32
	progCalls atomic.Int32
}

func (s *slowConcurrentPortal) FetchCurriculumPlan(_ context.Context, _ string) (*jwxt.ParsedCurriculumPlan, []byte, error) {
	s.planCalls.Add(1)
	time.Sleep(25 * time.Millisecond)
	return &jwxt.ParsedCurriculumPlan{
		PlanTitle:       "应用统计学 2025版",
		TotalRequired:   155,
		CategoryTargets: map[string]float64{"通识选修课": 10},
		Courses:         []jwxt.PlanCourse{{CourseCode: "C100", CourseName: "测试课", Credits: 2, SuggestedSemesters: []int{4}}},
	}, []byte("<html>concurrent-plan</html>"), nil
}

func (s *slowConcurrentPortal) FetchAcademicProgress(_ context.Context, _, _ string) (*jwxt.ParsedAcademicProgress, []byte, error) {
	s.progCalls.Add(1)
	time.Sleep(25 * time.Millisecond)
	return &jwxt.ParsedAcademicProgress{EarnedTotal: 40, Sections: []jwxt.ProgressSection{{Title: "通识课选修", EarnedCredits: 4}}}, []byte("concurrent-prog"), nil
}

func TestCurriculumSingleflightConcurrentNoNilDiagnostic(t *testing.T) {
	ctx := context.Background()
	svc := NewService(NewMemoryStore(), realtime.NewMemory(), &slowConcurrentPortal{}, "")
	now := time.Now().UnixMilli()

	const workers = 20
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, err := svc.GetDiagnostic(ctx, "u-conc", "25251004148", "CK", "2026-2027-2", nil, nil, nil, true, false, now)
			if err != nil {
				errs <- err
				return
			}
			if d == nil || !d.HasPlan || d.PlanTitle == "" {
				errs <- errors.New("concurrent caller received empty/nil diagnostic")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent singleflight error: %v", err)
	}
	if svc.portal.(*slowConcurrentPortal).planCalls.Load() != 1 {
		t.Fatalf("expected exactly 1 plan fetch, got %d", svc.portal.(*slowConcurrentPortal).planCalls.Load())
	}
}
