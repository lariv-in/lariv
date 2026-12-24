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
		code  string
		label string
	}{
		{LeaveCasual, "Casual (3 available)"},
		{LeaveSick, "Sick (1.5 available)"},
		{LeavePrivilege, "Privilege (0 available)"},
		{LeaveCO, "Comp-Off (CO) (0.5 available)"},
		{LeaveLWP, "Leave Without Pay (LWP) (unlimited)"},
	}
	if len(opts) != len(want) {
		t.Fatalf("got %d options, want %d", len(opts), len(want))
	}
	for i, w := range want {
		if opts[i].Code != w.code || opts[i].Label != w.label {
			t.Fatalf("option[%d]: got (%q, %q), want (%q, %q)", i, opts[i].Code, opts[i].Label, w.code, w.label)
		}
	}

	// Nil balance map falls back to 0 available for capped types and unlimited for LWP.
	nilOpts := leaveTypeOptionsFromTypes(LeaveTypes, nil)
	if nilOpts[0].Label != "Casual (0 available)" {
		t.Fatalf("nil balance casual: got %q", nilOpts[0].Label)
	}
	if nilOpts[4].Label != "Leave Without Pay (LWP) (unlimited)" {
		t.Fatalf("nil balance lwp: got %q", nilOpts[4].Label)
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
