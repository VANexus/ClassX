package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestGlobalCourseMetadataMigration(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "courses.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE global_courses (
		class_id TEXT PRIMARY KEY, category TEXT, endpoint TEXT, course_code TEXT, course_name TEXT,
		teacher TEXT, schedule_raw TEXT, room TEXT, capacity INTEGER, seats INTEGER, conflict_text TEXT, observed_at INTEGER
	);
	INSERT INTO global_courses VALUES ('a', '通识课', 'ggxxkxkOper', '101', '示例课', '', '', '', 50, 4, '', 123);`)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	want := Course{
		ID: "a", ClassID: "a", Category: "通识课", Endpoint: "ggxxkxkOper",
		CourseName: "示例课", CourseCode: "101", Capacity: 50, Seats: 4, ObservedAt: 123,
	}
	check := func() {
		t.Helper()
		list, err := s.ListGlobalCourses(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 1 || list[0] != want {
			t.Fatalf("got %+v, want %+v", list, want)
		}
	}
	check()
	previous := want
	want.Campus, want.Credits = "广州校区", "1.5"
	want.Module, want.CourseType = "文学与艺术", "通识选修课程"
	if err := s.ReplaceGlobalCourses(ctx, []Course{previous, want}); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(); err != nil {
		t.Fatal(err)
	}
	check()
}
