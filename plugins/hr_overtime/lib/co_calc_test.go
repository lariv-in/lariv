package lib

import (
	"testing"
	"time"
)

func ts(y int, m time.Month, d, hh, mm int) time.Time {
	return time.Date(y, m, d, hh, mm, 0, 0, time.UTC)
}

func tod(hh, mm int) *time.Time {
	t := time.Date(0, 1, 1, hh, mm, 0, 0, time.UTC)
	return &t
}

func durPtr(d time.Duration) *time.Duration { return &d }

func TestDebounceIntervals(t *testing.T) {
	ivs := []TimeInterval{
		{Start: ts(2026, 1, 5, 13, 0), End: ts(2026, 1, 5, 17, 0)},
		{Start: ts(2026, 1, 5, 9, 0), End: ts(2026, 1, 5, 12, 0)},
		{Start: ts(2026, 1, 5, 12, 10), End: ts(2026, 1, 5, 12, 50)}, // 10m gap before, 10m gap after
		{Start: ts(2026, 1, 5, 18, 0), End: ts(2026, 1, 5, 20, 0)},  // 60m gap
	}
	got := DebounceIntervals(ivs, 15*time.Minute)
	if len(got) != 2 {
		t.Fatalf("expected 2 debounced intervals, got %d: %+v", len(got), got)
	}
	if !got[0].Start.Equal(ts(2026, 1, 5, 9, 0)) || !got[0].End.Equal(ts(2026, 1, 5, 17, 0)) {
		t.Fatalf("unexpected first interval: %+v", got[0])
	}
	if !got[1].Start.Equal(ts(2026, 1, 5, 18, 0)) || !got[1].End.Equal(ts(2026, 1, 5, 20, 0)) {
		t.Fatalf("unexpected second interval: %+v", got[1])
	}
}

func TestComputeOvertimeMetrics_COLeavesAndDebounce(t *testing.T) {
	// Shift 09:00-18:00 (9h), workingHours 8h, minOvertime 2h, debounce 15m.
	// Attendance: 09:00-12:00, 12:10-18:00 (debounced), and 18:10-22:20 (debounced).
	att := []TimeInterval{
		{Start: ts(2026, 1, 5, 9, 0), End: ts(2026, 1, 5, 12, 0)},
		{Start: ts(2026, 1, 5, 12, 10), End: ts(2026, 1, 5, 18, 0)},
		{Start: ts(2026, 1, 5, 18, 10), End: ts(2026, 1, 5, 22, 20)},
	}
	m := ComputeOvertimeMetrics(att, nil, tod(9, 0), tod(18, 0), durPtr(8*time.Hour), 2*time.Hour, 15*time.Minute, time.UTC)
	if m.COLeavesEarned != 2 {
		t.Fatalf("expected 2 CO leaves, got %d", m.COLeavesEarned)
	}
	if m.CountedOvertime != 4*time.Hour {
		t.Fatalf("expected 4h counted overtime, got %v", m.CountedOvertime)
	}
	if m.IgnoredOvertime != 4*time.Hour+20*time.Minute {
		t.Fatalf("expected 4h20m ignored overtime, got %v", m.IgnoredOvertime)
	}
	if m.LastOvertimeEnd == nil || !m.LastOvertimeEnd.Equal(ts(2026, 1, 5, 22, 20)) {
		t.Fatalf("unexpected LastOvertimeEnd: %v", m.LastOvertimeEnd)
	}
}

func TestComputeOvertimeMetrics_NegativeIgnoredAndWorkingHoursGate(t *testing.T) {
	// Shift 09:00-18:00 (9h), workingHours 8h, minOvertime 2h.
	// Attended 14:00-18:00 (4h inside shift -> 5h absence, < 8h workingHours) and 18:30-21:30 (3h outside shift).
	att := []TimeInterval{
		{Start: ts(2026, 1, 6, 14, 0), End: ts(2026, 1, 6, 18, 0)},
		{Start: ts(2026, 1, 6, 18, 30), End: ts(2026, 1, 6, 21, 30)},
	}
	m := ComputeOvertimeMetrics(att, nil, tod(9, 0), tod(18, 0), durPtr(8*time.Hour), 2*time.Hour, 15*time.Minute, time.UTC)
	if m.COLeavesEarned != 0 || m.CountedOvertime != 0 {
		t.Fatalf("expected 0 CO and 0 counted overtime when working hours not met, got %+v", m)
	}
	if m.IgnoredOvertime != -2*time.Hour {
		t.Fatalf("expected -2h ignored overtime (3h outside - 5h absence), got %v", m.IgnoredOvertime)
	}
}

func TestComputeOvertimeMetrics_OffHoursCountsForShiftNoOvertime(t *testing.T) {
	// Shift 09:00-18:00 (9h), workingHours 8h, minOvertime 2h.
	// Off hours 09:00-14:00 (5h); attended 14:00-20:30 (4h inside shift + 2h30m outside shift).
	// Effective shift = 9h (>= 8h workingHours, 0 absence).
	// Also extra attendance during off-hours 10:00-12:00 must NOT count as overtime.
	att := []TimeInterval{
		{Start: ts(2026, 1, 7, 10, 0), End: ts(2026, 1, 7, 12, 0)},
		{Start: ts(2026, 1, 7, 14, 0), End: ts(2026, 1, 7, 20, 30)},
	}
	off := []TimeInterval{
		{Start: ts(2026, 1, 7, 9, 0), End: ts(2026, 1, 7, 14, 0)},
	}
	m := ComputeOvertimeMetrics(att, off, tod(9, 0), tod(18, 0), durPtr(8*time.Hour), 2*time.Hour, 10*time.Minute, time.UTC)
	if m.COLeavesEarned != 1 {
		t.Fatalf("expected 1 CO leave, got %d", m.COLeavesEarned)
	}
	if m.CountedOvertime != 2*time.Hour {
		t.Fatalf("expected 2h counted overtime, got %v", m.CountedOvertime)
	}
	if m.IgnoredOvertime != 2*time.Hour+30*time.Minute {
		t.Fatalf("expected 2h30m ignored overtime, got %v", m.IgnoredOvertime)
	}
}

func TestComputeOvertimeMetrics_ZeroChunkForShortAttendance(t *testing.T) {
	att := []TimeInterval{
		{Start: ts(2026, 1, 8, 9, 0), End: ts(2026, 1, 8, 19, 30)}, // 1h30m outside 09:00-18:00
	}
	m := ComputeOvertimeMetrics(att, nil, tod(9, 0), tod(18, 0), durPtr(8*time.Hour), 2*time.Hour, 15*time.Minute, time.UTC)
	if m.COLeavesEarned != 0 || m.CountedOvertime != 0 {
		t.Fatalf("expected 0 CO leaves for < minOvertime, got %+v", m)
	}
	if m.IgnoredOvertime != 90*time.Minute {
		t.Fatalf("expected 1h30m ignored overtime, got %v", m.IgnoredOvertime)
	}
}
