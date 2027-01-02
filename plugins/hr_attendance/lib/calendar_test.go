package lib

import (
	"testing"
	"time"

	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
)

func TestParseCalendarMonthAndFormatDuration(t *testing.T) {
	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, ist)

	if y, m := parseCalendarMonth("2026-03", now, ist); y != 2026 || m != time.March {
		t.Fatalf("got (%d, %v), want (2026, March)", y, m)
	}
	if y, m := parseCalendarMonth("invalid", now, ist); y != 2026 || m != time.December {
		t.Fatalf("fallback: got (%d, %v), want (2026, December)", y, m)
	}
	if got := formatCalendarDuration(0); got != "0m" {
		t.Fatalf("got %q, want 0m", got)
	}
	if got := formatCalendarDuration(45 * time.Minute); got != "45m" {
		t.Fatalf("got %q, want 45m", got)
	}
	if got := formatCalendarDuration(8 * time.Hour); got != "8h" {
		t.Fatalf("got %q, want 8h", got)
	}
	if got := formatCalendarDuration(8*time.Hour + 30*time.Minute); got != "8h 30m" {
		t.Fatalf("got %q, want 8h 30m", got)
	}
}

func TestBuildEmployeeCalendar(t *testing.T) {
	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	// Today is Dec 10, 2026 (Thu). Joining date is Dec 2, 2026 (Wed).
	now := time.Date(2026, 12, 10, 9, 30, 0, 0, ist)
	doj := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	var resolved []hrholidays.ResolvedDay
	for d := 1; d <= 31; d++ {
		dt := time.Date(2026, 12, d, 0, 0, 0, 0, ist)
		dayType := hrholidays.DayWorking
		isWorking := true
		if dt.Weekday() == time.Sunday {
			dayType = hrholidays.DayWeekend
			isWorking = false
		}
		if d == 4 {
			dayType = hrholidays.DayHoliday
			isWorking = false
		}
		if d == 8 {
			dayType = hrholidays.DayOff
			isWorking = false
		}
		resolved = append(resolved, hrholidays.ResolvedDay{
			Date:         dt,
			DateKey:      dt.Format("2006-01-02"),
			DayType:      dayType,
			IsWorkingDay: isWorking,
		})
	}

	end2 := time.Date(2026, 12, 2, 17, 30, 0, 0, ist)
	end3 := time.Date(2026, 12, 3, 13, 0, 0, 0, ist)
	atts := []calendarAttendanceEntry{
		{ID: 1, StartedAt: time.Date(2026, 12, 2, 9, 0, 0, 0, ist), EndedAt: &end2, Href: "/dashboard/hr/attendances/1"},
		{ID: 2, StartedAt: time.Date(2026, 12, 3, 9, 0, 0, 0, ist), EndedAt: &end3, Href: "/dashboard/hr/attendances/2"},
		{ID: 3, StartedAt: time.Date(2026, 12, 10, 9, 5, 0, 0, ist), EndedAt: nil, Href: "/dashboard/hr/attendances/3"},
	}
	leaves := []calendarLeaveEntry{
		{ID: 10, LeaveType: hrleaves.LeaveCasual, DayPart: hrleaves.DayPartSecondHalf, StartDate: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), Href: "/dashboard/hr/leaves/10"},
		{ID: 11, LeaveType: hrleaves.LeaveSick, DayPart: hrleaves.DayPartFull, StartDate: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), Href: "/dashboard/hr/leaves/11"},
	}
	holidayTitles := map[string]string{"2026-12-04": "Company Day"}
	offBlocks := []calendarOffBlock{
		{Title: "Maintenance Off", Kind: hrholidays.OffBlockUnscheduled, Start: time.Date(2026, 12, 8, 0, 0, 0, 0, ist), End: time.Date(2026, 12, 9, 0, 0, 0, 0, ist)},
	}
	overtimes := []calendarOvertimeEntry{
		{ID: 21, WorkDate: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), Status: "approved", WeightedOvertime: 2 * time.Hour, Href: "/dashboard/hr/overtime/queue/21"},
		{ID: 22, WorkDate: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), Status: "pending", WeightedOvertime: 90 * time.Minute, Href: "/dashboard/hr/overtime/queue/22"},
		{ID: 23, WorkDate: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC), Status: "rejected", WeightedOvertime: time.Hour, Href: "/dashboard/hr/overtime/queue/23"},
		{ID: 24, WorkDate: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC), Status: "pending", WeightedOvertime: 0, Href: "/dashboard/hr/overtime/queue/24"},
		{ID: 25, WorkDate: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), Status: "approved", WeightedOvertime: 3 * time.Hour, Href: "/dashboard/hr/overtime/queue/25"},
	}

	weeks, summary := buildEmployeeCalendar(2026, time.December, now, ist, &doj, resolved, atts, leaves, holidayTitles, offBlocks, overtimes)
	if len(weeks) != 5 {
		t.Fatalf("expected 5 weeks for Dec 2026, got %d", len(weeks))
	}

	byDate := map[string]string{}
	badgeByDate := map[string]string{}
	allBadgesByDate := map[string][]string{}
	badgeKindByDate := map[string][]string{}
	badgeHrefByDate := map[string][]string{}
	for _, w := range weeks {
		if len(w) != 7 {
			t.Fatalf("week length = %d, want 7", len(w))
		}
		for _, c := range w {
			if c.InMonth {
				byDate[c.DateKey] = c.Status
				if len(c.Badges) > 0 {
					badgeByDate[c.DateKey] = c.Badges[0].Label
				}
				for _, b := range c.Badges {
					allBadgesByDate[c.DateKey] = append(allBadgesByDate[c.DateKey], b.Label)
					badgeKindByDate[c.DateKey] = append(badgeKindByDate[c.DateKey], b.Kind)
					badgeHrefByDate[c.DateKey] = append(badgeHrefByDate[c.DateKey], b.Href)
				}
			}
		}
	}

	if byDate["2026-12-01"] != "pre_joining" {
		t.Fatalf("dec 1 = %q, want pre_joining", byDate["2026-12-01"])
	}
	if byDate["2026-12-02"] != "present" || byDate["2026-12-03"] != "present" {
		t.Fatalf("dec 2/3 = %q/%q, want present/present", byDate["2026-12-02"], byDate["2026-12-03"])
	}
	if byDate["2026-12-04"] != "holiday" || badgeByDate["2026-12-04"] != "Company Day" {
		t.Fatalf("dec 4 = %q (%q), want holiday (Company Day)", byDate["2026-12-04"], badgeByDate["2026-12-04"])
	}
	if byDate["2026-12-05"] != "absent" {
		t.Fatalf("dec 5 = %q, want absent", byDate["2026-12-05"])
	}
	if byDate["2026-12-06"] != "weekend" {
		t.Fatalf("dec 6 = %q, want weekend", byDate["2026-12-06"])
	}
	if byDate["2026-12-07"] != "leave" {
		t.Fatalf("dec 7 = %q, want leave", byDate["2026-12-07"])
	}
	if byDate["2026-12-08"] != "off_day" || badgeByDate["2026-12-08"] != "Maintenance Off" {
		t.Fatalf("dec 8 = %q (%q), want off_day (Maintenance Off)", byDate["2026-12-08"], badgeByDate["2026-12-08"])
	}
	if byDate["2026-12-09"] != "absent" {
		t.Fatalf("dec 9 = %q, want absent", byDate["2026-12-09"])
	}
	if byDate["2026-12-10"] != "open" {
		t.Fatalf("dec 10 = %q, want open", byDate["2026-12-10"])
	}
	if byDate["2026-12-11"] != "upcoming" {
		t.Fatalf("dec 11 = %q, want upcoming", byDate["2026-12-11"])
	}

	// Verify approved & pending overtime badges and links, while rejected/zero/out-of-month entries are excluded.
	foundApproved := false
	for i, lbl := range allBadgesByDate["2026-12-02"] {
		if lbl == "OT 2h" && badgeKindByDate["2026-12-02"][i] == "overtime_approved" && badgeHrefByDate["2026-12-02"][i] == "/dashboard/hr/overtime/queue/21" {
			foundApproved = true
		}
	}
	if !foundApproved {
		t.Fatalf("dec 2 missing approved overtime badge, got labels=%v kinds=%v hrefs=%v", allBadgesByDate["2026-12-02"], badgeKindByDate["2026-12-02"], badgeHrefByDate["2026-12-02"])
	}
	foundPending := false
	for i, lbl := range allBadgesByDate["2026-12-03"] {
		if lbl == "OT 1h 30m (pending)" && badgeKindByDate["2026-12-03"][i] == "overtime_pending" && badgeHrefByDate["2026-12-03"][i] == "/dashboard/hr/overtime/queue/22" {
			foundPending = true
		}
	}
	if !foundPending {
		t.Fatalf("dec 3 missing pending overtime badge, got labels=%v kinds=%v hrefs=%v", allBadgesByDate["2026-12-03"], badgeKindByDate["2026-12-03"], badgeHrefByDate["2026-12-03"])
	}
	for _, k := range badgeKindByDate["2026-12-04"] {
		if k == "overtime_approved" || k == "overtime_pending" {
			t.Fatalf("dec 4 should not include rejected overtime, got kinds=%v", badgeKindByDate["2026-12-04"])
		}
	}
	for _, k := range badgeKindByDate["2026-12-05"] {
		if k == "overtime_approved" || k == "overtime_pending" {
			t.Fatalf("dec 5 should not include zero-duration overtime, got kinds=%v", badgeKindByDate["2026-12-05"])
		}
	}

	// Present: Dec 2, 3, 10 = 3. Absent: Dec 5, 9 = 2. Leave: 0.5 (Dec 3) + 1 (Dec 7) = 1.5.
	// Holidays/Off: 4 Sundays (6, 13, 20, 27) + Dec 4 holiday + Dec 8 off_day = 6.
	// Total worked: 8h 30m (Dec 2) + 4h (Dec 3) = 12h 30m.
	// Approved OT: 2h (Dec 2). Pending OT: 1h 30m (Dec 3).
	if summary.PresentDays != "3" || summary.AbsentDays != "2" || summary.LeaveDays != "1.5" ||
		summary.HolidayOffDays != "6" || summary.TotalWorked != "12h 30m" ||
		summary.ApprovedOvertime != "2h" || summary.PendingOvertime != "1h 30m" {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}
