package lib

import (
	"testing"
	"time"
)

func TestResolveDayFromData(t *testing.T) {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	ws := time.Date(0, 1, 1, 9, 30, 0, 0, time.UTC)
	we := time.Date(0, 1, 1, 18, 30, 0, 0, time.UTC)
	exp := 8 * time.Hour

	sched := WorkSchedule{
		Name:                "Default",
		Timezone:            "Asia/Kolkata",
		WeeklyOffDays:       []int16{int16(time.Sunday)},
		WorkStart:           &ws,
		WorkEnd:             &we,
		ExpectedHours:       &exp,
		WeekendOTMultiplier: 1.5,
		HolidayOTMultiplier: 2.0,
	}

	// 1. Regular Monday -> DayWorking with shift
	mon := time.Date(2026, 12, 7, 10, 0, 0, 0, loc)
	rMon := ResolveDayFromData(mon, sched, nil, nil)
	if !rMon.IsWorkingDay || rMon.DayType != DayWorking || rMon.ExpectedShift == nil || rMon.ExpectedHours != 8*time.Hour {
		t.Fatalf("unexpected Monday resolution: %+v", rMon)
	}

	// 2. Sunday -> DayWeekend, non-working, 1.5x OT multiplier
	sun := time.Date(2026, 12, 6, 10, 0, 0, 0, loc)
	rSun := ResolveDayFromData(sun, sched, nil, nil)
	if rSun.IsWorkingDay || rSun.DayType != DayWeekend || rSun.ExpectedShift != nil || rSun.OTMultiplier != 1.5 {
		t.Fatalf("unexpected Sunday resolution: %+v", rSun)
	}

	// 3. Working override on Sunday -> DayWorking
	rSunOverride := ResolveDayFromData(sun, sched, []HolidayEvent{{Date: "2026-12-06", Kind: HolidayWorkingOverride}}, nil)
	if !rSunOverride.IsWorkingDay || rSunOverride.DayType != DayWorking || rSunOverride.ExpectedShift == nil {
		t.Fatalf("unexpected Sunday override resolution: %+v", rSunOverride)
	}

	// 4. Public holiday on Monday -> DayHoliday, non-working, 2.0x OT multiplier
	rHol := ResolveDayFromData(mon, sched, []HolidayEvent{{Date: "2026-12-07", Kind: HolidayPublic}}, nil)
	if rHol.IsWorkingDay || rHol.DayType != DayHoliday || rHol.ExpectedShift != nil || rHol.OTMultiplier != 2.0 {
		t.Fatalf("unexpected Holiday resolution: %+v", rHol)
	}

	// 5. Unscheduled day off on Monday -> DayOff, non-working
	monStart := time.Date(2026, 12, 7, 0, 0, 0, 0, loc)
	monEnd := time.Date(2026, 12, 8, 0, 0, 0, 0, loc)
	rOff := ResolveDayFromData(mon, sched, nil, []OffBlock{{Kind: OffBlockUnscheduled, Start: monStart, End: monEnd}})
	if rOff.IsWorkingDay || rOff.DayType != DayOff || rOff.ExpectedShift != nil {
		t.Fatalf("unexpected DayOff resolution: %+v", rOff)
	}

	// 6. Paid off (excused 2h) on Monday -> still DayWorking, ExcusedIntervals populated
	paidStart := time.Date(2026, 12, 7, 16, 30, 0, 0, loc)
	paidEnd := time.Date(2026, 12, 7, 18, 30, 0, 0, loc)
	rPaid := ResolveDayFromData(mon, sched, nil, []OffBlock{{Kind: OffBlockPaidOff, Start: paidStart, End: paidEnd}})
	if !rPaid.IsWorkingDay || rPaid.DayType != DayWorking || len(rPaid.ExcusedIntervals) != 1 || rPaid.ExcusedIntervals[0].Duration() != 2*time.Hour {
		t.Fatalf("unexpected PaidOff resolution: %+v", rPaid)
	}
}
