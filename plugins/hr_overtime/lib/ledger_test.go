package lib

import (
	"testing"
	"time"

	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
)

func TestComputeDayOvertime_WorkingVsHoliday(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	shiftStart := time.Date(2026, 12, 7, 9, 30, 0, 0, loc)
	shiftEnd := time.Date(2026, 12, 7, 18, 30, 0, 0, loc)

	// 1. Working day: 09:30-21:00 (9h inside shift, 2h30m outside shift), minOT=2h, schedExpected=8h
	// Quantized OT = floor_div(2h30m, 2h) * 2h = 2h; CO = floor(2h / 8h) = 0.
	workingDay := hrholidays.ResolvedDay{
		DateKey:       "2026-12-07",
		DayType:       hrholidays.DayWorking,
		IsWorkingDay:  true,
		ExpectedShift: &hrholidays.TimeInterval{Start: shiftStart, End: shiftEnd},
		ExpectedHours: 8 * time.Hour,
		OTMultiplier:  1.0,
	}
	attWork := []TimeInterval{
		{Start: shiftStart, End: time.Date(2026, 12, 7, 21, 0, 0, 0, loc)},
	}
	resWork := ComputeDayOvertime(workingDay, attWork, 2*time.Hour, 8*time.Hour)
	if resWork.OvertimeDuration != 2*time.Hour {
		t.Fatalf("working day OT = %v, want 2h", resWork.OvertimeDuration)
	}
	if resWork.WeightedOvertime != 2*time.Hour {
		t.Fatalf("working day weighted OT = %v, want 2h", resWork.WeightedOvertime)
	}
	if resWork.ProposedCO != 0 {
		t.Fatalf("working day proposed CO = %.1f, want 0", resWork.ProposedCO)
	}
	if resWork.UndertimeDuration != 0 {
		t.Fatalf("working day undertime = %v, want 0", resWork.UndertimeDuration)
	}

	// 2. Public Holiday: 10:00-14:30 (4h30m), minOT=2h, 2.0x multiplier, schedExpected=8h
	// Quantized OT = floor_div(4h30m, 2h) * 2h = 4h; Weighted OT = 8h; CO = floor(4h / 8h) = 0.
	holiday := hrholidays.ResolvedDay{
		DateKey:       "2026-12-08",
		DayType:       hrholidays.DayHoliday,
		IsWorkingDay:  false,
		ExpectedShift: nil,
		OTMultiplier:  2.0,
	}
	attHol := []TimeInterval{
		{Start: time.Date(2026, 12, 8, 10, 0, 0, 0, loc), End: time.Date(2026, 12, 8, 14, 30, 0, 0, loc)},
	}
	resHol := ComputeDayOvertime(holiday, attHol, 2*time.Hour, 8*time.Hour)
	if resHol.OvertimeDuration != 4*time.Hour {
		t.Fatalf("holiday OT = %v, want 4h", resHol.OvertimeDuration)
	}
	if resHol.WeightedOvertime != 8*time.Hour {
		t.Fatalf("holiday weighted OT = %v, want 8h", resHol.WeightedOvertime)
	}
	if resHol.ProposedCO != 0 {
		t.Fatalf("holiday proposed CO = %.1f, want 0", resHol.ProposedCO)
	}

	// 3. Public Holiday full-day + extra: 09:00-18:30 (9h30m), minOT=2h, 2.0x multiplier, schedExpected=8h
	// Quantized OT = floor_div(9h30m, 2h) * 2h = 8h; Weighted OT = 16h; CO = floor(8h / 8h) = 1.
	attHolFull := []TimeInterval{
		{Start: time.Date(2026, 12, 8, 9, 0, 0, 0, loc), End: time.Date(2026, 12, 8, 18, 30, 0, 0, loc)},
	}
	resHolFull := ComputeDayOvertime(holiday, attHolFull, 2*time.Hour, 8*time.Hour)
	if resHolFull.OvertimeDuration != 8*time.Hour {
		t.Fatalf("holiday full OT = %v, want 8h", resHolFull.OvertimeDuration)
	}
	if resHolFull.WeightedOvertime != 16*time.Hour {
		t.Fatalf("holiday full weighted OT = %v, want 16h", resHolFull.WeightedOvertime)
	}
	if resHolFull.ProposedCO != 1.0 {
		t.Fatalf("holiday full proposed CO = %.1f, want 1.0", resHolFull.ProposedCO)
	}
}

func TestComputeDayOvertime_MultipleSegmentsAndExactMinOT(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	shiftStart := time.Date(2026, 12, 9, 9, 0, 0, 0, loc)
	shiftEnd := time.Date(2026, 12, 9, 17, 0, 0, 0, loc)

	workingDay := hrholidays.ResolvedDay{
		DateKey:       "2026-12-09",
		DayType:       hrholidays.DayWorking,
		IsWorkingDay:  true,
		ExpectedShift: &hrholidays.TimeInterval{Start: shiftStart, End: shiftEnd},
		ExpectedHours: 8 * time.Hour,
		OTMultiplier:  1.0,
	}

	// Before shift: 07:30-09:00 (1h30m < 2h -> filtered out)
	// Inside shift: 09:00-17:00 (8h)
	// After shift:  18:00-20:00 (exactly 2h -> 2h) and 21:00-23:30 (2h30m -> 2h)
	// Total actual_overtime = 4h; CO = floor(4h / 8h) = 0.
	att := []TimeInterval{
		{Start: time.Date(2026, 12, 9, 7, 30, 0, 0, loc), End: shiftStart},
		{Start: shiftStart, End: shiftEnd},
		{Start: time.Date(2026, 12, 9, 18, 0, 0, 0, loc), End: time.Date(2026, 12, 9, 20, 0, 0, 0, loc)},
		{Start: time.Date(2026, 12, 9, 21, 0, 0, 0, loc), End: time.Date(2026, 12, 9, 23, 30, 0, 0, loc)},
	}
	res := ComputeDayOvertime(workingDay, att, 2*time.Hour, 8*time.Hour)
	if res.OvertimeDuration != 4*time.Hour {
		t.Fatalf("multi-segment OT = %v, want 4h", res.OvertimeDuration)
	}
	if res.ProposedCO != 0 {
		t.Fatalf("multi-segment CO = %.1f, want 0", res.ProposedCO)
	}
}

func TestScheduleExpectedHours_FallbackToShift(t *testing.T) {
	ws := time.Date(0, 1, 1, 9, 30, 0, 0, time.UTC)
	we := time.Date(0, 1, 1, 18, 30, 0, 0, time.UTC)
	sched := hrholidays.WorkSchedule{WorkStart: &ws, WorkEnd: &we}
	if got := scheduleExpectedHours(sched); got != 9*time.Hour {
		t.Fatalf("scheduleExpectedHours = %v, want 9h", got)
	}
	exp := 8 * time.Hour
	sched.ExpectedHours = &exp
	if got := scheduleExpectedHours(sched); got != 8*time.Hour {
		t.Fatalf("scheduleExpectedHours with explicit = %v, want 8h", got)
	}
}
