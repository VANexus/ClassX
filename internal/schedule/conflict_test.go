package schedule

import "testing"

func TestDetectConflicts(t *testing.T) {
	items := []Item{
		{ID: "a", Name: "数理统计", ScheduleRaw: "1-16单周 星期三 7-8节"},
		{ID: "b", Name: "党史(双周)", ScheduleRaw: "1-16双周 星期三 7-8节"},
		{ID: "c", Name: "大学英语", ScheduleRaw: "1-16周 星期三 7-8节"},
	}
	conflicts := DetectConflicts(items)
	if len(conflicts) != 2 {
		t.Fatalf("expected 2 conflicts (a-c, b-c), got %+v", conflicts)
	}
	for _, cp := range conflicts {
		if (cp.AID == "a" && cp.BID == "b") || (cp.AID == "b" && cp.BID == "a") {
			t.Fatalf("odd and even week courses should not conflict: %+v", cp)
		}
	}
}

func TestTimetableWeeks(t *testing.T) {
	slots := ParseSlots("6,8,11,13周 星期二 7-8节\n1-16周(单) 星期四 5-6节<BR />1-16双周 星期四 5-6节")
	if len(slots) != 3 || slots[0].WeekMask != 1<<6|1<<8|1<<11|1<<13 || slots[1].WeekMask&slots[2].WeekMask != 0 {
		t.Fatalf("week parsing: %+v", slots)
	}
	if slotsConflict(slots, ParseSlots("7周 星期二 7-8节")) != "" || slotsConflict(slots, ParseSlots("8周 星期二 8-9节")) == "" {
		t.Fatal("incorrect irregular week overlap")
	}
}
