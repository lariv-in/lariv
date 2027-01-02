package lib

import (
	"context"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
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
	if len(LeaveTypes) != 5 {
		t.Fatalf("expected 5 hardcoded leave types, got %d", len(LeaveTypes))
	}
	for _, code := range []string{"casual", "sick", "privilege", "co", "lwp"} {
		lt, ok := GetLeaveType(code)
		if !ok {
			t.Fatalf("expected leave type %q to exist", code)
		}
		if lt.Name == "" || LeaveTypeName(code) != lt.Name {
			t.Fatalf("unexpected name for %q: %q / %q", code, lt.Name, LeaveTypeName(code))
		}
		if code == LeaveLWP {
			if !lt.AllowNegativeBalance {
				t.Fatal("expected lwp to allow negative balance")
			}
		} else if lt.AllowNegativeBalance {
			t.Fatalf("expected %q to disallow negative balance", code)
		}
	}
	lwp, _ := GetLeaveType(LeaveLWP)
	if lwp.IsPaid {
		t.Fatal("expected lwp to be unpaid (IsPaid=false)")
	}
	if lwp.AccrualMode != AccrualNone {
		t.Fatalf("expected lwp AccrualMode=%q, got %q", AccrualNone, lwp.AccrualMode)
	}
	if _, ok := GetLeaveType("nonexistent"); ok {
		t.Fatal("expected nonexistent leave type to return false")
	}
	if got := LeaveTypeName("nonexistent"); got != "nonexistent" {
		t.Fatalf("expected fallback to code, got %q", got)
	}
}

func TestFilterEligibleLeaveTypes(t *testing.T) {
	codesOf := func(types []LeaveType) string {
		var out string
		for i, lt := range types {
			if i > 0 {
				out += ","
			}
			out += lt.Code
		}
		return out
	}

	// No dates selected (requestedDays=0): hides zero/negative balances and probation privilege.
	bals := map[string]float64{"casual": 2, "sick": 0, "privilege": 5, "co": 0}
	got := FilterEligibleLeaveTypes(LeaveTypes, bals, nil, false, 0)
	if codes := codesOf(got); codes != "casual,lwp" {
		t.Fatalf("no-date filter: got %q, want casual,lwp", codes)
	}

	// Probation completed + CO positive + casual exact balance (2 == 2): all eligible except sick (0 < 2).
	bals2 := map[string]float64{"casual": 2, "sick": 1.5, "privilege": 3, "co": 2.5}
	got2 := FilterEligibleLeaveTypes(LeaveTypes, bals2, nil, true, 2)
	if codes := codesOf(got2); codes != "casual,privilege,co,lwp" {
		t.Fatalf("2-day filter: got %q, want casual,privilege,co,lwp", codes)
	}

	// Explicit enabled=false override hides leave type even with positive balance.
	disabled := map[string]bool{"casual": true, "co": true}
	got3 := FilterEligibleLeaveTypes(LeaveTypes, bals2, disabled, true, 1)
	if codes := codesOf(got3); codes != "sick,privilege,lwp" {
		t.Fatalf("disabled filter: got %q, want sick,privilege,lwp", codes)
	}

	// Half-day request (0.5) allows sick with 0.5 balance but rejects 0.25.
	balsHalf := map[string]float64{"casual": 0.25, "sick": 0.5, "privilege": 0, "co": 0}
	got4 := FilterEligibleLeaveTypes(LeaveTypes, balsHalf, nil, true, 0.5)
	if codes := codesOf(got4); codes != "sick,lwp" {
		t.Fatalf("half-day filter: got %q, want sick,lwp", codes)
	}
}

func TestLeaveTypeOptionsIncludeAvailableCounts(t *testing.T) {
	bals := map[string]float64{
		LeaveCasual:    3,
		LeaveSick:      1.5,
		LeavePrivilege: 0,
		LeaveCO:        0.5,
	}
	opts := leaveTypeOptionsFromTypes(LeaveTypes, bals)
	want := []struct {
		code        string
		label       string
		description string
	}{
		{LeaveCasual, "Casual", "3 available"},
		{LeaveSick, "Sick", "1.5 available"},
		{LeavePrivilege, "Privilege", "0 available"},
		{LeaveCO, "Comp-Off (CO)", "0.5 available"},
		{LeaveLWP, "Leave Without Pay (LWP)", "Unlimited"},
	}
	if len(opts) != len(want) {
		t.Fatalf("got %d options, want %d", len(opts), len(want))
	}
	for i, w := range want {
		if opts[i].Code != w.code || opts[i].Label != w.label || opts[i].Description != w.description {
			t.Fatalf("option[%d]: got (%q, %q, %q), want (%q, %q, %q)", i, opts[i].Code, opts[i].Label, opts[i].Description, w.code, w.label, w.description)
		}
	}

	// Nil balance map falls back to 0 available for capped types and Unlimited for LWP.
	nilOpts := leaveTypeOptionsFromTypes(LeaveTypes, nil)
	if nilOpts[0].Label != "Casual" || nilOpts[0].Description != "0 available" {
		t.Fatalf("nil balance casual: got (%q, %q)", nilOpts[0].Label, nilOpts[0].Description)
	}
	if nilOpts[4].Label != "Leave Without Pay (LWP)" || nilOpts[4].Description != "Unlimited" {
		t.Fatalf("nil balance lwp: got (%q, %q)", nilOpts[4].Label, nilOpts[4].Description)
	}
}

func TestResolveLeaveTargetUser(t *testing.T) {
	// Non-superadmin must NEVER call getParam and must always get fallbackUID.
	called := false
	uid, uidStr, err := resolveLeaveTargetUser(false, 42, func(key string) string {
		called = true
		return "999"
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if called {
		t.Fatal("non-superadmin must not read applied_by_id from request")
	}
	if uid != 42 || uidStr != "42" {
		t.Fatalf("got (%d, %q), want (42, \"42\")", uid, uidStr)
	}

	// Superadmin reads applied_by_id.
	uid, uidStr, err = resolveLeaveTargetUser(true, 1, func(key string) string {
		if key != "applied_by_id" {
			t.Fatalf("unexpected key %q", key)
		}
		return "77"
	})
	if err != nil || uid != 77 || uidStr != "77" {
		t.Fatalf("superadmin valid: got (%d, %q, %v), want (77, \"77\", nil)", uid, uidStr, err)
	}

	// Superadmin missing/invalid applied_by_id returns error.
	if _, _, err := resolveLeaveTargetUser(true, 1, func(string) string { return "" }); err == nil {
		t.Fatal("expected error for empty applied_by_id as superadmin")
	}
	if _, _, err := resolveLeaveTargetUser(true, 1, func(string) string { return "0" }); err == nil {
		t.Fatal("expected error for zero applied_by_id as superadmin")
	}
}

func TestIsPrivilegeLeaveEligible(t *testing.T) {
	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	probEnd := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)

	if IsPrivilegeLeaveEligible(nil, time.Date(2026, 12, 25, 10, 0, 0, 0, ist), ist) {
		t.Fatal("nil probation_end_date must disallow privilege leave")
	}
	if IsPrivilegeLeaveEligible(&probEnd, time.Date(2026, 12, 23, 23, 59, 0, 0, ist), ist) {
		t.Fatal("day before probation end must disallow privilege leave")
	}
	if IsPrivilegeLeaveEligible(&probEnd, time.Date(2026, 12, 24, 23, 59, 0, 0, ist), ist) {
		t.Fatal("probation end date itself must disallow privilege leave (inclusive)")
	}
	if !IsPrivilegeLeaveEligible(&probEnd, time.Date(2026, 12, 25, 0, 1, 0, 0, ist), ist) {
		t.Fatal("day after probation end must allow privilege leave")
	}
	// UTC is still Dec 24 19:00, IST is Dec 25 00:30 -> eligible in IST.
	if !IsPrivilegeLeaveEligible(&probEnd, time.Date(2026, 12, 24, 19, 0, 0, 0, time.UTC), ist) {
		t.Fatal("expected IST civil date rollover to make privilege leave eligible")
	}
}

func TestResolveEffectiveAccrualConfig(t *testing.T) {
	casual, _ := GetLeaveType(LeaveCasual)
	month := 3
	global := &hr.LeaveCalcPreference{
		LeaveType:           LeaveCasual,
		ConsecutiveRequired: 1,
		LeaveAllocated:      2,
		ScheduleKind:        "monthly",
		Month:               &month,
		DaySpec:             "last",
		Timezone:            "Asia/Kolkata",
	}

	// Inherits global default when override is nil.
	eff := ResolveEffectiveAccrualConfig(casual, global, nil)
	if !eff.Enabled || eff.AccrualAmount != 2 || eff.ScheduleKind != "monthly" || eff.ScheduleDay != "last" {
		t.Fatalf("unexpected inherited config: %+v", eff)
	}

	// Full override supersedes every field.
	enabled := true
	amt := 12.5
	kind := "yearly"
	m := 6
	day := "15"
	consec := int64(5)
	maxBal := 24.0
	ov := &EmployeeLeaveAllocation{
		UserID:              7,
		LeaveType:           LeaveCasual,
		Enabled:             &enabled,
		AccrualAmount:       &amt,
		ScheduleKind:        &kind,
		ScheduleMonth:       &m,
		ScheduleDay:         &day,
		ConsecutiveRequired: &consec,
		MaxBalance:          &maxBal,
	}
	effOv := ResolveEffectiveAccrualConfig(casual, global, ov)
	if !effOv.Enabled || effOv.AccrualAmount != 12.5 || effOv.ScheduleKind != "yearly" ||
		effOv.ScheduleMonth == nil || *effOv.ScheduleMonth != 6 || effOv.ScheduleDay != "15" ||
		effOv.ConsecutiveRequired != 5 || effOv.MaxBalance == nil || *effOv.MaxBalance != 24.0 {
		t.Fatalf("unexpected overridden config: %+v", effOv)
	}

	// Explicit disable turns off accrual even when global has amount > 0.
	disabled := false
	effDis := ResolveEffectiveAccrualConfig(casual, global, &EmployeeLeaveAllocation{Enabled: &disabled})
	if effDis.Enabled {
		t.Fatal("expected explicit Enabled=false override to disable accrual")
	}

	// LWP and CO are never auto-accrued.
	for _, code := range []string{LeaveLWP, LeaveCO} {
		lt, _ := GetLeaveType(code)
		effNever := ResolveEffectiveAccrualConfig(lt, global, ov)
		if effNever.Enabled || effNever.AccrualAmount != 0 {
			t.Fatalf("expected %s to never auto-accrue, got %+v", code, effNever)
		}
	}
}

func TestParseAllocationFormItem(t *testing.T) {
	lt, _ := GetLeaveType(LeaveCasual)
	month := 1
	gp := &hr.LeaveCalcPreference{LeaveType: LeaveCasual, LeaveAllocated: 1, ScheduleKind: "monthly", Month: &month, DaySpec: "1", Timezone: "Asia/Kolkata"}

	vals := map[string]string{
		"casual_enabled":              "true",
		"casual_accrual_amount":       "1.5",
		"casual_schedule_kind":        "yearly",
		"casual_schedule_month":       "4",
		"casual_schedule_day":         "15",
		"casual_consecutive_required": "2",
		"casual_max_balance":          "18",
	}
	alloc, _, err := parseAllocationFormItem("casual", 10, lt, gp, func(k string) string { return vals[k] })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if alloc.Enabled == nil || !*alloc.Enabled || alloc.AccrualAmount == nil || *alloc.AccrualAmount != 1.5 ||
		alloc.ScheduleKind == nil || *alloc.ScheduleKind != "yearly" || alloc.ScheduleMonth == nil || *alloc.ScheduleMonth != 4 ||
		alloc.ScheduleDay == nil || *alloc.ScheduleDay != "15" || alloc.ConsecutiveRequired == nil || *alloc.ConsecutiveRequired != 2 ||
		alloc.MaxBalance == nil || *alloc.MaxBalance != 18 {
		t.Fatalf("unexpected parsed allocation: %+v", alloc)
	}

	// Impossible yearly date (Feb 31) must be rejected.
	bad := map[string]string{
		"casual_schedule_kind":  "yearly",
		"casual_schedule_month": "2",
		"casual_schedule_day":   "31",
	}
	if _, _, err := parseAllocationFormItem("casual", 10, lt, gp, func(k string) string { return bad[k] }); err == nil {
		t.Fatal("expected error for invalid yearly date Feb 31")
	}
}

func TestMonthlyAccrualRate(t *testing.T) {
	cases := []struct {
		name string
		eff  EffectiveAccrualConfig
		want float64
	}{
		{
			name: "yearly 12 scales to 1",
			eff:  EffectiveAccrualConfig{Enabled: true, AccrualAmount: 12, ScheduleKind: hr.ScheduleYearly},
			want: 1,
		},
		{
			name: "yearly 6 scales to 0.5",
			eff:  EffectiveAccrualConfig{Enabled: true, AccrualAmount: 6, ScheduleKind: hr.ScheduleYearly},
			want: 0.5,
		},
		{
			name: "yearly 10 rounds to 0.83",
			eff:  EffectiveAccrualConfig{Enabled: true, AccrualAmount: 10, ScheduleKind: hr.ScheduleYearly},
			want: 0.83,
		},
		{
			name: "monthly 1.5 stays 1.5",
			eff:  EffectiveAccrualConfig{Enabled: true, AccrualAmount: 1.5, ScheduleKind: hr.ScheduleMonthly},
			want: 1.5,
		},
		{
			name: "disabled returns 0",
			eff:  EffectiveAccrualConfig{Enabled: false, AccrualAmount: 12, ScheduleKind: hr.ScheduleYearly},
			want: 0,
		},
	}
	for _, tc := range cases {
		if got := MonthlyAccrualRate(tc.eff); got != tc.want {
			t.Fatalf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDuePeriodicPeriodsScalingAndJoiningDate(t *testing.T) {
	dt := func(y int, m time.Month, d int) *time.Time {
		v := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		return &v
	}
	keys := func(periods []PeriodicAccrualPeriod) string {
		var s string
		for i, p := range periods {
			if i > 0 {
				s += ","
			}
			s += p.Key
		}
		return s
	}

	yearly12 := EffectiveAccrualConfig{
		Enabled:       true,
		AccrualAmount: 12,
		ScheduleKind:  hr.ScheduleYearly,
		ScheduleMonth: intPtr(1),
		ScheduleDay:   "1",
	}

	// Existing employee in April gets 4 monthly credits (not 12 lump sum).
	p, yr, err := DuePeriodicPeriods(yearly12, dt(2024, 5, 10), hr.CivilDate{Year: 2026, Month: 4, Day: 10})
	if err != nil || yr != 2026 || len(p) != 4 || p[0].Amount != 1 || keys(p) != "monthly:2026-01,monthly:2026-02,monthly:2026-03,monthly:2026-04" {
		t.Fatalf("existing april: err=%v yr=%d periods=%+v", err, yr, p)
	}

	// Nil joining date treats employee as existing.
	p, yr, err = DuePeriodicPeriods(yearly12, nil, hr.CivilDate{Year: 2026, Month: 3, Day: 10})
	if err != nil || yr != 2026 || len(p) != 3 || keys(p) != "monthly:2026-01,monthly:2026-02,monthly:2026-03" {
		t.Fatalf("nil doj: err=%v yr=%d periods=%+v", err, yr, p)
	}

	// Joined on 1st of month: joining month IS counted.
	p, _, err = DuePeriodicPeriods(yearly12, dt(2026, 7, 1), hr.CivilDate{Year: 2026, Month: 12, Day: 24})
	if err != nil || len(p) != 6 || keys(p) != "monthly:2026-07,monthly:2026-08,monthly:2026-09,monthly:2026-10,monthly:2026-11,monthly:2026-12" {
		t.Fatalf("joined jul 1: err=%v periods=%+v", err, p)
	}

	// Joined after 1st: joining month gets 0, only full months after joining count.
	p, _, err = DuePeriodicPeriods(yearly12, dt(2026, 7, 15), hr.CivilDate{Year: 2026, Month: 12, Day: 24})
	if err != nil || len(p) != 5 || keys(p) != "monthly:2026-08,monthly:2026-09,monthly:2026-10,monthly:2026-11,monthly:2026-12" {
		t.Fatalf("joined jul 15: err=%v periods=%+v", err, p)
	}

	// Joined Jan 1 gets full 12 months; joined Jan 15 gets 11 months.
	p, _, _ = DuePeriodicPeriods(yearly12, dt(2026, 1, 1), hr.CivilDate{Year: 2026, Month: 12, Day: 24})
	if len(p) != 12 {
		t.Fatalf("joined jan 1: got %d periods, want 12", len(p))
	}
	p, _, _ = DuePeriodicPeriods(yearly12, dt(2026, 1, 15), hr.CivilDate{Year: 2026, Month: 12, Day: 24})
	if len(p) != 11 {
		t.Fatalf("joined jan 15: got %d periods, want 11", len(p))
	}

	// Joined in December after the 1st gets 0 for the joining year.
	p, _, _ = DuePeriodicPeriods(yearly12, dt(2026, 12, 10), hr.CivilDate{Year: 2026, Month: 12, Day: 24})
	if len(p) != 0 {
		t.Fatalf("joined dec 10: got %d periods, want 0", len(p))
	}

	// Future joiner gets 0.
	p, _, _ = DuePeriodicPeriods(yearly12, dt(2027, 1, 1), hr.CivilDate{Year: 2026, Month: 12, Day: 24})
	if len(p) != 0 {
		t.Fatalf("future joiner: got %d periods, want 0", len(p))
	}

	// Yearly 10 rounds each month to 0.83.
	yearly10 := yearly12
	yearly10.AccrualAmount = 10
	p, _, err = DuePeriodicPeriods(yearly10, dt(2024, 1, 1), hr.CivilDate{Year: 2026, Month: 6, Day: 15})
	if err != nil || len(p) != 6 || p[0].Amount != 0.83 {
		t.Fatalf("yearly 10: err=%v periods=%+v", err, p)
	}

	// Yearly day 31 clamps to month end so shorter months still accrue.
	yearly31 := yearly12
	yearly31.ScheduleDay = "31"
	p, _, err = DuePeriodicPeriods(yearly31, dt(2024, 1, 1), hr.CivilDate{Year: 2026, Month: 4, Day: 30})
	if err != nil || len(p) != 4 || keys(p) != "monthly:2026-01,monthly:2026-02,monthly:2026-03,monthly:2026-04" {
		t.Fatalf("yearly day 31: err=%v periods=%+v", err, p)
	}

	// Monthly day 31 keeps skipping shorter months.
	monthly31 := EffectiveAccrualConfig{
		Enabled:       true,
		AccrualAmount: 1,
		ScheduleKind:  hr.ScheduleMonthly,
		ScheduleDay:   "31",
	}
	p, _, err = DuePeriodicPeriods(monthly31, dt(2024, 1, 1), hr.CivilDate{Year: 2026, Month: 4, Day: 30})
	if err != nil || len(p) != 2 || keys(p) != "monthly:2026-01,monthly:2026-03" {
		t.Fatalf("monthly day 31: err=%v periods=%+v", err, p)
	}

	// Monthly schedule respects joining date and schedule day.
	monthly15 := EffectiveAccrualConfig{
		Enabled:       true,
		AccrualAmount: 1.5,
		ScheduleKind:  hr.ScheduleMonthly,
		ScheduleDay:   "15",
	}
	p, _, err = DuePeriodicPeriods(monthly15, dt(2026, 9, 15), hr.CivilDate{Year: 2026, Month: 12, Day: 14})
	if err != nil || len(p) != 2 || p[0].Amount != 1.5 || keys(p) != "monthly:2026-10,monthly:2026-11" {
		t.Fatalf("monthly 15: err=%v periods=%+v", err, p)
	}

	// Fiscal year starting April (month 4).
	fiscal := EffectiveAccrualConfig{
		Enabled:       true,
		AccrualAmount: 12,
		ScheduleKind:  hr.ScheduleYearly,
		ScheduleMonth: intPtr(4),
		ScheduleDay:   "1",
	}
	p, yr, err = DuePeriodicPeriods(fiscal, dt(2025, 10, 1), hr.CivilDate{Year: 2026, Month: 2, Day: 15})
	if err != nil || yr != 2025 || len(p) != 5 || keys(p) != "monthly:2025-10,monthly:2025-11,monthly:2025-12,monthly:2026-01,monthly:2026-02" {
		t.Fatalf("fiscal feb: err=%v yr=%d periods=%+v", err, yr, p)
	}
	p, yr, err = DuePeriodicPeriods(fiscal, dt(2026, 4, 15), hr.CivilDate{Year: 2026, Month: 6, Day: 15})
	if err != nil || yr != 2026 || len(p) != 2 || keys(p) != "monthly:2026-05,monthly:2026-06" {
		t.Fatalf("fiscal jun: err=%v yr=%d periods=%+v", err, yr, p)
	}
}

func TestFormatEffectiveSummaryYearlyShowsMonthlyRate(t *testing.T) {
	lt, _ := GetLeaveType(LeaveCasual)
	got := formatEffectiveSummary(EffectiveAccrualConfig{
		LeaveType:     lt,
		Enabled:       true,
		AccrualAmount: 12,
		ScheduleKind:  hr.ScheduleYearly,
		ScheduleMonth: intPtr(1),
		ScheduleDay:   "1",
	})
	want := "12/yr (1/mo, month 1, day 1)"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFormatSignedDaysAndLeaveMenu(t *testing.T) {
	if got := formatSignedDays(1); got != "+1" {
		t.Fatalf("got %q, want +1", got)
	}
	if got := formatSignedDays(0.83); got != "+0.83" {
		t.Fatalf("got %q, want +0.83", got)
	}
	if got := formatSignedDays(-1.5); got != "-1.5" {
		t.Fatalf("got %q, want -1.5", got)
	}
	if got := formatSignedDays(0); got != "0" {
		t.Fatalf("got %q, want 0", got)
	}
	if got := leaveMenu("/dashboard/hr/leaves/journal"); got != "leaves" {
		t.Fatalf("got %q, want leaves", got)
	}
}

func TestBuildLeaveSummaryCards(t *testing.T) {
	cards := buildLeaveSummaryCards([]LeaveBalanceSummary{
		{Code: LeaveCasual, Name: "Casual", IsPaid: true, Earned: 6, Used: 2, Balance: 4},
		{Code: LeaveSick, Name: "Sick", IsPaid: true, Earned: 3, Used: 0.5, Balance: 2.5},
		{Code: LeaveLWP, Name: "Leave Without Pay (LWP)", IsPaid: false, Earned: 0, Used: 1, Balance: -1},
	})
	if len(cards) != 5 {
		t.Fatalf("got %d cards, want 5", len(cards))
	}
	// Total Available sums floored paid balances only (4 + floor(2.5) = 6), excluding LWP.
	if cards[0].Title != "Total Available" || cards[0].Value != "6" || cards[0].Subtext != "Earned: 9" || cards[0].Tone != "success" {
		t.Fatalf("total available card = %+v", cards[0])
	}
	// Total Used sums floored used days (2 + floor(0.5) + 1 = 3) and breaks out paid vs LWP.
	if cards[1].Title != "Total Used" || cards[1].Value != "3" || cards[1].Subtext != "Paid: 2 · LWP: 1" || cards[1].Tone != "selection" {
		t.Fatalf("total used card = %+v", cards[1])
	}
	// Paid leave type cards show floored balance, used, and earned.
	if cards[2].Title != "Casual" || cards[2].Value != "4" || cards[2].Subtext != "Used: 2 · Earned: 6" {
		t.Fatalf("casual card = %+v", cards[2])
	}
	if cards[3].Title != "Sick" || cards[3].Value != "2" || cards[3].Subtext != "Used: 0 · Earned: 3" {
		t.Fatalf("sick card = %+v", cards[3])
	}
	// LWP card shows floored used count as unpaid/unlimited.
	if cards[4].Title != "Leave Without Pay (LWP)" || cards[4].Value != "1" || cards[4].Subtext != "Used · Unpaid (Unlimited)" {
		t.Fatalf("lwp card = %+v", cards[4])
	}

	// Verify each balance is floored before summing (not summed then floored).
	fracCards := buildLeaveSummaryCards([]LeaveBalanceSummary{
		{Code: LeaveCasual, Name: "Casual", IsPaid: true, Earned: 2.9, Used: 0.7, Balance: 1.8},
		{Code: LeaveSick, Name: "Sick", IsPaid: true, Earned: 2.9, Used: 0.7, Balance: 1.8},
		{Code: LeavePrivilege, Name: "Privilege", IsPaid: true, Earned: 2.9999999999999996, Used: 0, Balance: 2.9999999999999996},
		{Code: LeaveLWP, Name: "Leave Without Pay (LWP)", IsPaid: false, Earned: 0, Used: 0.9, Balance: -0.9},
	})
	// Balances: floor(1.8) + floor(1.8) + floor(3.0) = 1 + 1 + 3 = 5 (not floor(6.6) = 6).
	// Earned: floor(2.9) + floor(2.9) + floor(3.0) = 2 + 2 + 3 = 7 (not floor(8.8) = 8).
	if fracCards[0].Value != "5" || fracCards[0].Subtext != "Earned: 7" {
		t.Fatalf("fractional total available card = %+v", fracCards[0])
	}
	// Used: floor(0.7) + floor(0.7) + floor(0) + floor(0.9) = 0; LWP rounds to 0 so subtext stays "Paid leaves".
	if fracCards[1].Value != "0" || fracCards[1].Subtext != "Paid leaves" {
		t.Fatalf("fractional total used card = %+v", fracCards[1])
	}
	if fracCards[2].Value != "1" || fracCards[2].Subtext != "Used: 0 · Earned: 2" {
		t.Fatalf("fractional casual card = %+v", fracCards[2])
	}
	if fracCards[4].Value != "3" || fracCards[4].Subtext != "Used: 0 · Earned: 3" {
		t.Fatalf("float-tolerance privilege card = %+v", fracCards[4])
	}
	if fracCards[5].Value != "0" {
		t.Fatalf("fractional lwp card = %+v", fracCards[5])
	}
}

func TestParseJournalAmountAndSafeRedirect(t *testing.T) {
	if got, err := parseJournalAmount("1.236"); err != nil || got != 1.24 {
		t.Fatalf("got (%v, %v), want (1.24, nil)", got, err)
	}
	if got, err := parseJournalAmount("-2.5"); err != nil || got != -2.5 {
		t.Fatalf("got (%v, %v), want (-2.5, nil)", got, err)
	}
	if _, err := parseJournalAmount("abc"); err == nil {
		t.Fatal("expected error for non-numeric amount")
	}
	if _, err := parseJournalAmount("NaN"); err == nil {
		t.Fatal("expected error for NaN")
	}
	if _, err := parseJournalAmount("10000"); err == nil {
		t.Fatal("expected error for out-of-range amount")
	}
	if got := safeJournalRedirect(nil, "/dashboard/hr/leaves/employees/3/journal"); got != "/dashboard/hr/leaves/employees/3/journal" {
		t.Fatalf("unexpected safe redirect: %q", got)
	}
	if got := safeJournalRedirect(nil, "https://evil.example/steal"); got != "/dashboard/hr/leaves" {
		t.Fatalf("expected unsafe external URL to fall back, got %q", got)
	}
	if got := safeJournalRedirect(nil, "/dashboard/hr/leaves"); got != "/dashboard/hr/leaves" {
		t.Fatalf("unexpected leaves redirect: %q", got)
	}
	codes := allocatableLeaveTypeCodes()
	if len(codes) != 3 || codes[0] != LeaveCasual || codes[1] != LeaveSick || codes[2] != LeavePrivilege {
		t.Fatalf("unexpected allocatable leave type codes: %v", codes)
	}
}
