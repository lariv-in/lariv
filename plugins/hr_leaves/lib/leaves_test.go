package lib

import (
	"context"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
)

func TestComputeWorkingDaysWithResolvedRange(t *testing.T) {
	app := &core.App{}
	app.SetItem(hrholidays.ResolveRangeFunc(func(ctx context.Context, userID int64, from, to time.Time) ([]hrholidays.ResolvedDay, error) {
		var out []hrholidays.ResolvedDay
		for cur := from; !cur.After(to); cur = cur.AddDate(0, 0, 1) {
			isWorking := cur.Weekday() != time.Sunday && cur.Day() != 8 // Dec 8 is a holiday
			out = append(out, hrholidays.ResolvedDay{
				Date:         cur,
				DateKey:      cur.Format("2006-01-02"),
				IsWorkingDay: isWorking,
			})
		}
		return out, nil
	}), "hr_holidays", "services", "resolve_range")

	// Dec 6 (Sun) to Dec 9 (Wed): Dec 6 is weekend, Dec 8 is holiday -> 2 working days (Dec 7, Dec 9)
	sd := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	ed := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)

	days, err := ComputeWorkingDays(context.Background(), app, nil, 1, sd, ed, DayPartFull, false)
	if err != nil {
		t.Fatal(err)
	}
	if days != 2 {
		t.Fatalf("got %.1f working days, want 2", days)
	}

	// With sandwich rule enabled -> 4 days
	daysSandwich, err := ComputeWorkingDays(context.Background(), app, nil, 1, sd, ed, DayPartFull, true)
	if err != nil {
		t.Fatal(err)
	}
	if daysSandwich != 4 {
		t.Fatalf("got %.1f sandwich days, want 4", daysSandwich)
	}

	// Single day half-day -> 0.5
	half, err := ComputeWorkingDays(context.Background(), app, nil, 1, ed, ed, DayPartFirstHalf, false)
	if err != nil || half != 0.5 {
		t.Fatalf("got %.1f (%v), want 0.5", half, err)
	}
}

func TestHardcodedLeaveTypes(t *testing.T) {
	if len(LeaveTypes) != 4 {
		t.Fatalf("expected 4 hardcoded leave types, got %d", len(LeaveTypes))
	}
	for _, code := range []string{"casual", "sick", "privilege", "co"} {
		lt, ok := GetLeaveType(code)
		if !ok {
			t.Fatalf("expected leave type %q to exist", code)
		}
		if lt.Name == "" || LeaveTypeName(code) != lt.Name {
			t.Fatalf("unexpected name for %q: %q / %q", code, lt.Name, LeaveTypeName(code))
		}
	}
	if _, ok := GetLeaveType("nonexistent"); ok {
		t.Fatal("expected nonexistent leave type to return false")
	}
	if got := LeaveTypeName("nonexistent"); got != "nonexistent" {
		t.Fatalf("expected fallback to code, got %q", got)
	}
	opts := loadLeaveTypeOptions()
	if len(opts) != 4 {
		t.Fatalf("expected 4 leave type options, got %d", len(opts))
	}
}
