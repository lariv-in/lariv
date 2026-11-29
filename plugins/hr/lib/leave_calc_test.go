package lib

import (
	"reflect"
	"testing"
	"time"
)

func cd(year int, month time.Month, day int) CivilDate {
	d, ok := NewCivilDate(year, month, day)
	if !ok {
		panic("invalid test date")
	}
	return d
}

func cdSet(dates ...CivilDate) map[CivilDate]struct{} {
	out := make(map[CivilDate]struct{}, len(dates))
	for _, d := range dates {
		out[d] = struct{}{}
	}
	return out
}

func TestMonthlyLastDayIsDueOnThatDay(t *testing.T) {
	schedule := LeaveSchedule{
		Kind:  ScheduleKindMonthly,
		Month: 1,
		Day:   DaySpec{IsLast: true},
	}
	if period, ok := DuePeriod(schedule, cd(2026, 2, 27)); ok {
		t.Fatalf("expected not due on 2026-02-27, got %q", period)
	}
	if period, ok := DuePeriod(schedule, cd(2026, 2, 28)); !ok || period != "monthly:2026-02" {
		t.Fatalf("expected monthly:2026-02, got (%q, %v)", period, ok)
	}
	if period, ok := DuePeriod(schedule, cd(2024, 2, 29)); !ok || period != "monthly:2024-02" {
		t.Fatalf("expected monthly:2024-02, got (%q, %v)", period, ok)
	}
	if period, ok := DuePeriod(schedule, cd(2026, 10, 30)); ok {
		t.Fatalf("expected not due on 2026-10-30, got %q", period)
	}
	if period, ok := DuePeriod(schedule, cd(2026, 10, 31)); !ok || period != "monthly:2026-10" {
		t.Fatalf("expected monthly:2026-10, got (%q, %v)", period, ok)
	}
}

func TestMonthlyDay31SkipsShorterMonths(t *testing.T) {
	schedule := LeaveSchedule{
		Kind:  ScheduleKindMonthly,
		Month: 1,
		Day:   DaySpec{Day: 31},
	}
	if period, ok := DuePeriod(schedule, cd(2026, 4, 30)); ok {
		t.Fatalf("expected not due on 2026-04-30, got %q", period)
	}
	if period, ok := DuePeriod(schedule, cd(2026, 3, 31)); !ok || period != "monthly:2026-03" {
		t.Fatalf("expected monthly:2026-03, got (%q, %v)", period, ok)
	}
}

func TestYearlyLastIs31December(t *testing.T) {
	schedule := LeaveSchedule{
		Kind:  ScheduleKindYearly,
		Month: 6,
		Day:   DaySpec{IsLast: true},
	}
	if period, ok := DuePeriod(schedule, cd(2026, 12, 30)); ok {
		t.Fatalf("expected not due on 2026-12-30, got %q", period)
	}
	if period, ok := DuePeriod(schedule, cd(2026, 12, 31)); !ok || period != "yearly:2026" {
		t.Fatalf("expected yearly:2026, got (%q, %v)", period, ok)
	}
}

func TestYearlyMonthAndDay(t *testing.T) {
	schedule := LeaveSchedule{
		Kind:  ScheduleKindYearly,
		Month: 3,
		Day:   DaySpec{Day: 15},
	}
	if period, ok := DuePeriod(schedule, cd(2026, 3, 14)); ok {
		t.Fatalf("expected not due on 2026-03-14, got %q", period)
	}
	if period, ok := DuePeriod(schedule, cd(2026, 3, 15)); !ok || period != "yearly:2026" {
		t.Fatalf("expected yearly:2026, got (%q, %v)", period, ok)
	}
}

func TestYearlyRejectsImpossibleDates(t *testing.T) {
	if err := ValidateSchedule(LeaveSchedule{Kind: ScheduleKindYearly, Month: 2, Day: DaySpec{Day: 31}}); err == nil {
		t.Fatal("expected error for Feb 31")
	}
	if err := ValidateSchedule(LeaveSchedule{Kind: ScheduleKindYearly, Month: 2, Day: DaySpec{Day: 29}}); err != nil {
		t.Fatalf("expected Feb 29 to be valid, got %v", err)
	}
	if err := ValidateSchedule(LeaveSchedule{Kind: ScheduleKindMonthly, Month: 1, Day: DaySpec{Day: 31}}); err != nil {
		t.Fatalf("expected monthly day 31 to be valid, got %v", err)
	}
}

func TestWeekendsAndHolidaysDoNotBreakOrCount(t *testing.T) {
	monday := cd(2026, 3, 2)
	if monday.Weekday() != time.Monday {
		t.Fatalf("expected Monday, got %v", monday.Weekday())
	}
	closed := cdSet(
		cd(2026, 3, 2),
		cd(2026, 3, 3),
		cd(2026, 3, 4),
		cd(2026, 3, 5),
		cd(2026, 3, 6),
		cd(2026, 3, 9),
	)
	holidays := cdSet(cd(2026, 3, 4))
	streaks := CollectStreaks(monday, cd(2026, 3, 10), closed, holidays, nil, 5)
	want := [][]CivilDate{{
		cd(2026, 3, 2),
		cd(2026, 3, 3),
		cd(2026, 3, 5),
		cd(2026, 3, 6),
		cd(2026, 3, 9),
	}}
	if !reflect.DeepEqual(streaks, want) {
		t.Fatalf("got %v, want %v", streaks, want)
	}
}

func TestMissingPunchAndApprovedLeaveBreakTheStreak(t *testing.T) {
	start := cd(2026, 3, 2)
	closed := cdSet(
		cd(2026, 3, 2),
		cd(2026, 3, 3),
		cd(2026, 3, 5),
		cd(2026, 3, 6),
	)
	broken := CollectStreaks(start, cd(2026, 3, 10), closed, nil, nil, 2)
	want := [][]CivilDate{
		{cd(2026, 3, 2), cd(2026, 3, 3)},
		{cd(2026, 3, 5), cd(2026, 3, 6)},
	}
	if !reflect.DeepEqual(broken, want) {
		t.Fatalf("broken: got %v, want %v", broken, want)
	}

	approved := cdSet(cd(2026, 3, 4))
	withLeave := CollectStreaks(
		start,
		cd(2026, 3, 10),
		cdSet(
			cd(2026, 3, 2),
			cd(2026, 3, 3),
			cd(2026, 3, 4),
			cd(2026, 3, 5),
			cd(2026, 3, 6),
		),
		nil,
		approved,
		2,
	)
	if !reflect.DeepEqual(withLeave, want) {
		t.Fatalf("withLeave: got %v, want %v", withLeave, want)
	}
}

func TestUsedDatesAreExcludedFromTheNextStreak(t *testing.T) {
	used := cdSet(cd(2026, 3, 6))
	closed := cdSet(
		cd(2026, 3, 2),
		cd(2026, 3, 3),
		cd(2026, 3, 4),
		cd(2026, 3, 5),
		cd(2026, 3, 6),
		cd(2026, 3, 9),
		cd(2026, 3, 10),
	)
	today := cd(2026, 3, 11)
	start, ok := RangeStart(used, closed, today)
	if !ok {
		t.Fatal("expected start date")
	}
	if start != cd(2026, 3, 7) {
		t.Fatalf("got start %v, want 2026-03-07", start)
	}
	streaks := CollectStreaks(start, today, closed, nil, nil, 2)
	want := [][]CivilDate{{cd(2026, 3, 9), cd(2026, 3, 10)}}
	if !reflect.DeepEqual(streaks, want) {
		t.Fatalf("got %v, want %v", streaks, want)
	}
}

func TestPrivilegeGrantsEachCompleteStreakAndLeavesTheRest(t *testing.T) {
	days := []CivilDate{
		cd(2026, 3, 2),
		cd(2026, 3, 3),
		cd(2026, 3, 4),
		cd(2026, 3, 5),
		cd(2026, 3, 6),
	}
	chunks := PrivilegeGrantChunks(days, 2)
	want := [][]CivilDate{
		{cd(2026, 3, 2), cd(2026, 3, 3)},
		{cd(2026, 3, 4), cd(2026, 3, 5)},
	}
	if !reflect.DeepEqual(chunks, want) {
		t.Fatalf("got %v, want %v", chunks, want)
	}
	if got := PrivilegeGrantChunks(days, 0); len(got) != 0 {
		t.Fatalf("expected empty chunks for threshold 0, got %v", got)
	}
}

func TestLeaveAllocatedRejectsNonIntegers(t *testing.T) {
	if _, err := parseLeaveAllocated("2", "Casual"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := parseLeaveAllocated("0", "Casual"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := parseLeaveAllocated("-1", "Casual"); err == nil {
		t.Fatal("expected error for -1")
	}
	if _, err := parseLeaveAllocated("1.5", "Casual"); err == nil {
		t.Fatal("expected error for 1.5")
	}
}

func TestNextHourWaitLandsOnTheHour(t *testing.T) {
	now := time.Date(2026, 10, 9, 10, 30, 0, 0, time.UTC)
	wait := DurationUntilNextHour(now)
	if wait != 30*time.Minute {
		t.Fatalf("got %v, want 30m", wait)
	}
}

func TestTimezoneValidation(t *testing.T) {
	if TimezoneIsValid("") {
		t.Fatal("empty timezone must be invalid")
	}
	if !TimezoneIsValid("Asia/Kolkata") {
		t.Fatal("Asia/Kolkata should be valid")
	}
	if TimezoneIsValid("Mars/Olympus_Mons") {
		t.Fatal("invalid timezone should be rejected")
	}
}
