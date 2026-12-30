package schedule

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type scheduleVector struct {
	Name     string `json:"name"`
	Raw      string `json:"raw"`
	Expected []struct {
		Day         int   `json:"day"`
		StartPeriod int   `json:"startPeriod"`
		EndPeriod   int   `json:"endPeriod"`
		Weeks       []int `json:"weeks"`
	} `json:"expected"`
}

func maskToWeeks(mask uint32) []int {
	var out []int
	for w := 1; w <= 30; w++ {
		if mask&(1<<uint(w)) != 0 {
			out = append(out, w)
		}
	}
	return out
}

func maskToPeriodRange(mask uint16) (int, int) {
	start, end := 0, 0
	for p := 1; p <= 15; p++ {
		if mask&(1<<uint(p)) != 0 {
			if start == 0 {
				start = p
			}
			end = p
		}
	}
	return start, end
}

func TestSharedScheduleVectors(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "schedule_vectors.json"))
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	var vectors []scheduleVector
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatalf("unmarshal fixtures: %v", err)
	}
	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			slots := ParseSlots(v.Raw)
			if len(slots) != len(v.Expected) {
				t.Fatalf("raw=%q got %d slots (%+v), want %d", v.Raw, len(slots), slots, len(v.Expected))
			}
			for i, exp := range v.Expected {
				s := slots[i]
				sp, ep := maskToPeriodRange(s.PeriodMask)
				weeks := maskToWeeks(s.WeekMask)
				if s.DayOfWeek != exp.Day || sp != exp.StartPeriod || ep != exp.EndPeriod || !reflect.DeepEqual(weeks, exp.Weeks) {
					t.Errorf("slot %d mismatch: got day=%d %d-%d weeks=%v, want day=%d %d-%d weeks=%v",
						i, s.DayOfWeek, sp, ep, weeks, exp.Day, exp.StartPeriod, exp.EndPeriod, exp.Weeks)
				}
			}
		})
	}
}

func TestDetectConflictsOddEven(t *testing.T) {
	items := []Item{
		{ID: "a", Name: "A", ScheduleRaw: "1-16单周 星期一 3-4节"},
		{ID: "b", Name: "B", ScheduleRaw: "1-16双周 星期一 3-4节"},
		{ID: "c", Name: "C", ScheduleRaw: "1,3,5周 星期一 3-4节"},
	}
	conflicts := DetectConflicts(items)
	if len(conflicts) != 1 || conflicts[0].AID != "a" || conflicts[0].BID != "c" {
		t.Fatalf("unexpected conflicts: %+v", conflicts)
	}
}
