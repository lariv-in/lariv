package fragments

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestAttendanceListContextMenu(t *testing.T) {
	var buf bytes.Buffer
	err := AttendanceList(AttendanceListView{
		Action:   "/dashboard/hr/attendances",
		Page:     1,
		Pages:    1,
		PageSize: 25,
		Rows: []AttendanceRow{
			{
				ID:         1,
				UserName:   "Alice",
				Href:       "/dashboard/hr/attendances/1",
				EditHref:   "/dashboard/hr/attendances/1/edit",
				DeleteHref: "/dashboard/hr/attendances/1/delete",
			},
			{
				ID:       2,
				UserName: "Bob",
				Href:     "/dashboard/hr/attendances/2",
			},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`<div slot="context-menu">`,
		`<lariv-button-modal href="/dashboard/hr/attendances/1/edit" label="Edit" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal href="/dashboard/hr/attendances/1/delete" label="Delete" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if got := strings.Count(html, `slot="context-menu"`); got != 1 {
		t.Fatalf("expected 1 context-menu, got %d", got)
	}
}

func TestAttendanceTableFormRendersFormRoot(t *testing.T) {
	var buf bytes.Buffer
	err := AttendanceTableForm(AttendanceListView{
		Action:      "/dashboard/hr/attendances",
		PunchInHref: "/dashboard/hr/attendances/punch-in",
		Page:        1,
		Pages:       1,
		PageSize:    25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := strings.TrimSpace(buf.String())
	if !strings.HasPrefix(html, `<lariv-form method="QUERY"`) {
		t.Fatalf("expected <lariv-form method=\"QUERY\"> root, got %s", html)
	}
	if strings.Contains(html, "<lariv-attendance-punch") || strings.Contains(html, "<lariv-container-column") {
		t.Fatalf("unexpected outer page wrapper in AttendanceTableForm: %s", html)
	}
}

func TestPunchFormRendersFormRootWithError(t *testing.T) {
	var buf bytes.Buffer
	err := PunchForm("/dashboard/hr/attendances/punch-in", "Punch In", "location is required", true).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := strings.TrimSpace(buf.String())
	if !strings.HasPrefix(html, `<lariv-form method="POST"`) {
		t.Fatalf("expected <lariv-form method=\"POST\"> root, got %s", html)
	}
	if !strings.Contains(html, `<lariv-container-error slot="inputs" message="location is required"></lariv-container-error>`) {
		t.Fatalf("missing punch error in %s", html)
	}
	if strings.Contains(html, "<lariv-attendance-punch") || strings.Contains(html, "<lariv-table") {
		t.Fatalf("unexpected wrapper or table in PunchForm: %s", html)
	}
}

func TestAttendanceListPunchRowActiveAndDisabledStates(t *testing.T) {
	var buf bytes.Buffer
	err := AttendanceList(AttendanceListView{
		Action:       "/dashboard/hr/attendances",
		PunchInHref:  "/dashboard/hr/attendances/punch-in",
		PunchOutHref: "/dashboard/hr/attendances/punch-out",
		HasOpenPunch: false,
		Page:         1,
		Pages:        1,
		PageSize:     25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`class="hr-attendance-punch-row"`,
		`<lariv-attendance-punch data-punch-kind="in" data-punch-active>`,
		`<lariv-attendance-punch data-punch-kind="out">`,
		`<lariv-button-submit slot="actions">Punch In</lariv-button-submit>`,
		`<lariv-button-submit slot="actions" disabled>Punch Out</lariv-button-submit>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("when not punched in, missing %q in %s", want, html)
		}
	}

	buf.Reset()
	err = AttendanceList(AttendanceListView{
		Action:       "/dashboard/hr/attendances",
		PunchInHref:  "/dashboard/hr/attendances/punch-in",
		PunchOutHref: "/dashboard/hr/attendances/punch-out",
		HasOpenPunch: true,
		Page:         1,
		Pages:        1,
		PageSize:     25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html = buf.String()
	for _, want := range []string{
		`<lariv-attendance-punch data-punch-kind="in">`,
		`<lariv-attendance-punch data-punch-kind="out" data-punch-active>`,
		`<lariv-button-submit slot="actions" disabled>Punch In</lariv-button-submit>`,
		`<lariv-button-submit slot="actions">Punch Out</lariv-button-submit>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("when punched in, missing %q in %s", want, html)
		}
	}
}

func TestAttendanceListOpenStatusBannerAndCountdown(t *testing.T) {
	var buf bytes.Buffer
	err := AttendanceList(AttendanceListView{
		Action:             "/dashboard/hr/attendances",
		PunchInHref:        "/dashboard/hr/attendances/punch-in",
		PunchOutHref:       "/dashboard/hr/attendances/punch-out",
		HasOpenPunch:       true,
		OpenPunchStartedAt: "2026-12-10 19:03",
		AutoTimeoutAt:      "2026-12-11 04:03",
		AutoTimeoutISO:     "2026-12-10T22:33:00Z",
		Page:               1,
		Pages:              1,
		PageSize:           25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`class="hr-attendance-open-status"`,
		`Punched in at 2026-12-10 19:03 · Automatic timeout at 2026-12-11 04:03`,
		`data-punch-countdown="2026-12-10T22:33:00Z"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if strings.Contains(html, `<lariv-field-subtitle>Punched in at`) {
		t.Fatalf("expected prominent status banner instead of lariv-field-subtitle: %s", html)
	}
}

func TestAttendanceTableColumnControlsAndDefaults(t *testing.T) {
	row := AttendanceRow{
		ID:            1,
		UserName:      "Alice",
		StartedAt:     "2026-12-10 09:00",
		EndedAt:       "2026-12-10 17:00",
		EntryLocation: "12.971700, 77.594700",
		ExitLocation:  "12.971800, 77.594800",
		Href:          "/dashboard/hr/attendances/1",
	}

	var buf bytes.Buffer
	err := AttendanceTableForm(AttendanceListView{
		Action:   "/dashboard/hr/attendances",
		Rows:     []AttendanceRow{row},
		Page:     1,
		Pages:    1,
		PageSize: 25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`default-columns="id,user,started_at,ended_at"`,
		`<input type="checkbox" data-column="id" checked>`,
		`<input type="checkbox" data-column="user" checked>`,
		`<input type="checkbox" data-column="started_at" checked>`,
		`<input type="checkbox" data-column="ended_at" checked>`,
		`<input type="checkbox" data-column="entry_location">`,
		`<input type="checkbox" data-column="exit_location">`,
		`<span>ID</span>`,
		`<span>User</span>`,
		`<span>Started</span>`,
		`<span>Ended</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("default columns missing %q in %s", want, html)
		}
	}
	for _, unwanted := range []string{
		`<span>Entry location</span>`,
		`<span>Exit location</span>`,
		`12.971700, 77.594700`,
		`12.971800, 77.594800`,
	} {
		if strings.Contains(html, unwanted) {
			t.Fatalf("default columns should not render %q in %s", unwanted, html)
		}
	}

	buf.Reset()
	err = AttendanceTableForm(AttendanceListView{
		Action:   "/dashboard/hr/attendances",
		Rows:     []AttendanceRow{row},
		Enabled:  map[string]bool{"id": true, "entry_location": true, "exit_location": true},
		Page:     1,
		Pages:    1,
		PageSize: 25,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html = buf.String()
	for _, want := range []string{
		`<input type="checkbox" data-column="entry_location" checked>`,
		`<input type="checkbox" data-column="exit_location" checked>`,
		`<span>Entry location</span>`,
		`<span>Exit location</span>`,
		`12.971700, 77.594700`,
		`12.971800, 77.594800`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("explicit columns missing %q in %s", want, html)
		}
	}
	if strings.Contains(html, `<span>User</span>`) {
		t.Fatalf("unchecked User column should not render in %s", html)
	}
}

func TestEmployeeCalendarRender(t *testing.T) {
	var buf bytes.Buffer
	err := EmployeeCalendar(EmployeeCalendarView{
		Title:         "Calendar",
		EmployeeName:  "Alice",
		ScheduleName:  "Standard",
		DateOfJoining: "2026-01-15",
		Month:         "2026-12",
		Today:         "2026-12-06",
		MonthLabel:    "December 2026",
		PrevMonthHref: "/dashboard/hr/attendances/employees/1/calendar?month=2026-11",
		NextMonthHref: "/dashboard/hr/attendances/employees/1/calendar?month=2027-01",
		CreateHref:    "/dashboard/hr/attendances/create",
		Summary: CalendarSummaryView{
			PresentDays:      "3",
			AbsentDays:       "1",
			LeaveDays:        "1.5",
			HolidayOffDays:   "5",
			TotalWorked:      "24h 30m",
			ApprovedOvertime: "2h",
			PendingOvertime:  "1h 30m",
		},
		Weeks: [][]CalendarDayView{{
			{InMonth: false},
			{InMonth: true, Day: 1, DateKey: "2026-12-01", Status: "present", Hours: "8h", PrimaryHref: "/dashboard/hr/attendances/1", Badges: []CalendarBadgeView{
				{Label: "09:00–17:00", Kind: "present", Href: "/dashboard/hr/attendances/1"},
				{Label: "OT 2h", Kind: "overtime_approved", Href: "/dashboard/hr/overtime/queue/21"},
			}},
			{InMonth: true, Day: 2, DateKey: "2026-12-02", Status: "leave", Badges: []CalendarBadgeView{
				{Label: "Casual", Kind: "leave", Href: "/dashboard/hr/leaves/9"},
				{Label: "OT 1h 30m (pending)", Kind: "overtime_pending", Href: "/dashboard/hr/overtime/queue/22"},
			}},
			{InMonth: true, Day: 3, DateKey: "2026-12-03", Status: "holiday", Badges: []CalendarBadgeView{{Label: "Holiday", Kind: "holiday"}}},
			{InMonth: true, Day: 4, DateKey: "2026-12-04", Status: "absent", Badges: []CalendarBadgeView{{Label: "Absent", Kind: "absent"}}},
			{InMonth: true, Day: 5, DateKey: "2026-12-05", Status: "weekend", Badges: []CalendarBadgeView{{Label: "Weekly off", Kind: "weekend"}}},
			{InMonth: true, Day: 6, DateKey: "2026-12-06", Status: "upcoming", IsToday: true},
		}},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`title="Calendar"`,
		`Alice`,
		`<lariv-calendar`,
		`month="2026-12"`,
		`today="2026-12-06"`,
		`month=2026-11`,
		`month=2027-01`,
		`slot="summary"`,
		`24h 30m`,
		`Approved OT`,
		`2h`,
		`Pending OT`,
		`1h 30m`,
		`2026-12-01`,
		`09:00–17:00`,
		`OT 2h`,
		`/dashboard/hr/overtime/queue/21`,
		`OT 1h 30m (pending)`,
		`/dashboard/hr/overtime/queue/22`,
		`/dashboard/hr/leaves/9`,
		`overtime_approved`,
		`overtime_pending`,
		`legend=`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if strings.Contains(html, `<lariv-table`) {
		t.Fatalf("calendar page should not embed the attendance table: %s", html)
	}
}

func TestEmployeeCalendarWidgetRender(t *testing.T) {
	var buf bytes.Buffer
	err := EmployeeCalendarWidget(EmployeeCalendarView{
		Month:         "2026-11",
		Today:         "2026-12-06",
		PrevMonthHref: "/dashboard/hr/attendances/employees/1/calendar?month=2026-10",
		NextMonthHref: "/dashboard/hr/attendances/employees/1/calendar?month=2026-12",
		Summary: CalendarSummaryView{
			PresentDays:    "2",
			AbsentDays:     "0",
			LeaveDays:      "1",
			HolidayOffDays: "4",
			TotalWorked:    "16h",
		},
		Weeks: [][]CalendarDayView{{
			{InMonth: true, Day: 1, DateKey: "2026-11-01", Status: "present", Hours: "8h"},
		}},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if !strings.HasPrefix(strings.TrimSpace(html), "<lariv-calendar") {
		t.Fatalf("expected <lariv-calendar> root, got %s", html)
	}
	for _, want := range []string{
		`month="2026-11"`,
		`prev-href="/dashboard/hr/attendances/employees/1/calendar?month=2026-10"`,
		`next-href="/dashboard/hr/attendances/employees/1/calendar?month=2026-12"`,
		`slot="summary"`,
		`16h`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	for _, unwanted := range []string{`<lariv-detail-header`, `<lariv-detail`, `<lariv-container-column`} {
		if strings.Contains(html, unwanted) {
			t.Fatalf("partial calendar widget should not contain %q: %s", unwanted, html)
		}
	}
}

func TestEmployeeAttendanceRender(t *testing.T) {
	var buf bytes.Buffer
	err := EmployeeAttendance(EmployeeAttendanceView{
		Title:        "Attendance",
		EmployeeName: "Alice",
		ScheduleName: "Standard",
		Action:       "/dashboard/hr/attendances/employees/1/list",
		CreateHref:   "/dashboard/hr/attendances/create",
		Page:         1,
		Pages:        1,
		PageSize:     25,
		Rows: []EmployeeCalendarAttendanceRow{
			{ID: 1, Date: "2026-12-01", StartedAt: "09:00", EndedAt: "2026-12-01 17:00", Duration: "8h", Href: "/dashboard/hr/attendances/1", EditHref: "/dashboard/hr/attendances/1/edit", DeleteHref: "/dashboard/hr/attendances/1/delete"},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`title="Attendance"`,
		`Alice`,
		`Standard`,
		`action="/dashboard/hr/attendances/employees/1/list"`,
		`href="/dashboard/hr/attendances/1"`,
		`href="/dashboard/hr/attendances/1/edit"`,
		`8h`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if strings.Contains(html, `hr-cal-grid`) {
		t.Fatalf("attendance page should not embed the calendar grid: %s", html)
	}
}
