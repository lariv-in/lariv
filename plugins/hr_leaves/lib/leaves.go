package lib

import (
	"context"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
)

const (
	// StatusPending marks a leave application awaiting approval or rejection.
	StatusPending = "pending"
	// StatusApproved marks a leave application accepted with a corresponding
	// debit row in hr_leaves.hr_leave_journal.
	StatusApproved = "approved"
	// StatusRejected marks a leave application declined with no journal debit.
	StatusRejected = "rejected"

	// DayPartFull consumes every counted working day (or calendar day when
	// SandwichWeekendsHolidays is true) in [start_date, end_date].
	DayPartFull = "full"
	// DayPartFirstHalf requests a single-day 0.5-day leave for the first half.
	DayPartFirstHalf = "first_half"
	// DayPartSecondHalf requests a single-day 0.5-day leave for the second half.
	DayPartSecondHalf = "second_half"

	// AccrualNone disables automatic leave accrual.
	AccrualNone = "none"
	// AccrualPeriodic credits leaves on a calendar schedule via hr.DuePeriod.
	AccrualPeriodic = "periodic"
	// AccrualAttendanceStreak credits leaves after ConsecutiveRequired closed
	// working-day attendances without approved leave.
	AccrualAttendanceStreak = "attendance_streak"
	// AccrualCompOff marks compensatory-off leave credited externally (e.g. by
	// hr_overtime approval).
	AccrualCompOff = "comp_off"

	// LeaveCasual identifies casual leave.
	LeaveCasual = "casual"
	// LeaveSick identifies sick leave.
	LeaveSick = "sick"
	// LeavePrivilege identifies privilege (earned) leave.
	LeavePrivilege = "privilege"
	// LeaveCO identifies compensatory-off leave.
	LeaveCO = "co"
	// LeaveLWP identifies leave without pay (unpaid absence).
	LeaveLWP = "lwp"
)

// LeaveType describes a built-in leave category and its validation and accrual rules.
type LeaveType struct {
	Code                     string
	Name                     string
	IsActive                 bool
	IsPaid                   bool
	AllowNegativeBalance     bool
	AllowHalfDay             bool
	SandwichWeekendsHolidays bool
	AccrualMode              string
	AccrualAmount            float64
	ScheduleKind             string
	ScheduleMonth            *int
	ScheduleDay              string
	ConsecutiveRequired      int64
	MaxBalance               *float64
}

func intPtr(v int) *int { return &v }

// LeaveTypes defines the hardcoded leave types supported by hr_leaves.
var LeaveTypes = []LeaveType{
	{
		Code:                 "casual",
		Name:                 "Casual",
		IsActive:             true,
		IsPaid:               true,
		AllowNegativeBalance: false,
		AllowHalfDay:         true,
		AccrualMode:          AccrualPeriodic,
		ScheduleKind:         "monthly",
		ScheduleMonth:        intPtr(1),
		ScheduleDay:          "1",
		ConsecutiveRequired:  1,
	},
	{
		Code:                 "sick",
		Name:                 "Sick",
		IsActive:             true,
		IsPaid:               true,
		AllowNegativeBalance: false,
		AllowHalfDay:         true,
		AccrualMode:          AccrualPeriodic,
		ScheduleKind:         "monthly",
		ScheduleMonth:        intPtr(1),
		ScheduleDay:          "1",
		ConsecutiveRequired:  1,
	},
	{
		Code:                 "privilege",
		Name:                 "Privilege",
		IsActive:             true,
		IsPaid:               true,
		AllowNegativeBalance: false,
		AllowHalfDay:         true,
		AccrualMode:          AccrualAttendanceStreak,
		ScheduleKind:         "monthly",
		ScheduleMonth:        intPtr(1),
		ScheduleDay:          "1",
	},
	{
		Code:                 LeaveCO,
		Name:                 "Comp-Off (CO)",
		IsActive:             true,
		IsPaid:               true,
		AllowNegativeBalance: false,
		AllowHalfDay:         true,
		AccrualMode:          AccrualCompOff,
		ScheduleKind:         "monthly",
		ScheduleMonth:        intPtr(1),
		ScheduleDay:          "1",
	},
	{
		Code:                 LeaveLWP,
		Name:                 "Leave Without Pay (LWP)",
		IsActive:             true,
		IsPaid:               false,
		AllowNegativeBalance: true,
		AllowHalfDay:         true,
		AccrualMode:          AccrualNone,
	},
}

// GetLeaveType returns the hardcoded LeaveType for the given code.
func GetLeaveType(code string) (LeaveType, bool) {
	for _, lt := range LeaveTypes {
		if lt.Code == code {
			return lt, true
		}
	}
	return LeaveType{}, false
}

// LeaveTypeName returns the display name for a leave type code, falling back to code.
func LeaveTypeName(code string) string {
	if lt, ok := GetLeaveType(code); ok {
		return lt.Name
	}
	return code
}

// LeaveBalanceSummary holds aggregated journal totals for one active leave type.
type LeaveBalanceSummary struct {
	Code    string
	Name    string
	IsPaid  bool
	Earned  float64
	Used    float64
	Balance float64
}

// CreditJournalFunc is the bus signature published at
// hr_leaves.services.credit_journal.
type CreditJournalFunc func(ctx context.Context, userID int64, leaveCode string, amount float64, note string) (int64, error)

// DeleteJournalEntryFunc is the bus signature published at
// hr_leaves.services.delete_journal_entry.
type DeleteJournalEntryFunc func(ctx context.Context, journalID int64) error

// LeaveBalancesFunc is the bus signature published at
// hr_leaves.services.leave_balances.
type LeaveBalancesFunc func(ctx context.Context, userID int64) ([]LeaveBalanceSummary, error)

// UnpaidLeaveDaysFunc is the bus signature published at
// hr_leaves.services.unpaid_leave_days. When from and to are both zero, all
// approved unpaid leave days are summed; otherwise applications are clipped to
// [from, to].
type UnpaidLeaveDaysFunc func(ctx context.Context, userID int64, from, to time.Time) (float64, error)

func installServices(app *core.App) {
	set := func(name string, fn any) { app.SetItem(fn, routeOwner, "services", name) }
	set("credit_journal", CreditJournalFunc(func(ctx context.Context, userID int64, leaveCode string, amount float64, note string) (int64, error) {
		pool, err := poolOf(app)
		if err != nil {
			return 0, err
		}
		return CreditJournalByCode(ctx, pool, userID, leaveCode, amount, note)
	}))
	set("delete_journal_entry", DeleteJournalEntryFunc(func(ctx context.Context, journalID int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		_, err = pool.Exec(ctx, `DELETE FROM hr_leaves.hr_leave_journal WHERE id = $1`, journalID)
		return err
	}))
	set("leave_balances", LeaveBalancesFunc(func(ctx context.Context, userID int64) ([]LeaveBalanceSummary, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return LoadLeaveBalances(ctx, pool, userID)
	}))
	set("unpaid_leave_days", UnpaidLeaveDaysFunc(func(ctx context.Context, userID int64, from, to time.Time) (float64, error) {
		pool, err := poolOf(app)
		if err != nil {
			return 0, err
		}
		return ComputeUnpaidLeaveDays(ctx, app, pool, userID, from, to)
	}))
	installCRUDServices(app)
}

// CreditJournalByCode appends a journal entry for the given leave type code
// and returns the inserted row ID. It returns an error if leaveCode is not in
// LeaveTypes.
func CreditJournalByCode(ctx context.Context, pool *pgxpool.Pool, userID int64, leaveCode string, amount float64, note string) (int64, error) {
	lt, ok := GetLeaveType(leaveCode)
	if !ok {
		return 0, fmt.Errorf("leave type %q not found", leaveCode)
	}
	var id int64
	err := pool.QueryRow(ctx,
		`INSERT INTO hr_leaves.hr_leave_journal (created_at, user_id, leave_type, datetime, amount, note)
		 VALUES (now(), $1, $2, now(), $3, $4) RETURNING id`,
		userID, lt.Code, amount, note).Scan(&id)
	return id, err
}

// LoadLeaveBalances aggregates earned, used, and net balances from
// hr_leaves.hr_leave_journal for every active entry in LeaveTypes.
func LoadLeaveBalances(ctx context.Context, pool *pgxpool.Pool, userID int64) ([]LeaveBalanceSummary, error) {
	return loadLeaveBalancesScoped(ctx, pool, &userID)
}

func loadLeaveBalancesScoped(ctx context.Context, pool *pgxpool.Pool, scopeUserID *int64) ([]LeaveBalanceSummary, error) {
	query := `
		SELECT leave_type,
			COALESCE(SUM(CASE WHEN amount > 0 THEN amount ELSE 0 END), 0)::double precision,
			COALESCE(SUM(CASE WHEN amount < 0 THEN -amount ELSE 0 END), 0)::double precision,
			COALESCE(SUM(amount), 0)::double precision
		FROM hr_leaves.hr_leave_journal`
	var args []any
	if scopeUserID != nil {
		query += ` WHERE user_id = $1`
		args = append(args, *scopeUserID)
	}
	query += ` GROUP BY leave_type`
	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byCode := map[string]LeaveBalanceSummary{}
	for rows.Next() {
		var code string
		var earned, used, bal float64
		if err := rows.Scan(&code, &earned, &used, &bal); err != nil {
			return nil, err
		}
		byCode[code] = LeaveBalanceSummary{Code: code, Earned: earned, Used: used, Balance: bal}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]LeaveBalanceSummary, 0, len(LeaveTypes))
	for _, lt := range LeaveTypes {
		if !lt.IsActive {
			continue
		}
		s := byCode[lt.Code]
		s.Code = lt.Code
		s.Name = lt.Name
		s.IsPaid = lt.IsPaid
		out = append(out, s)
	}
	return out, nil
}

// unpaidLeaveTypeCodes returns all leave type codes marked unpaid (IsPaid == false).
func unpaidLeaveTypeCodes() []string {
	var codes []string
	for _, lt := range LeaveTypes {
		if !lt.IsPaid {
			codes = append(codes, lt.Code)
		}
	}
	return codes
}

// ComputeUnpaidLeaveDays returns total approved unpaid (e.g. LWP) leave days for
// userID. When both from and to are zero, all approved unpaid leave days are
// summed directly from hr_leaves.hr_leave_applications; otherwise each overlapping
// application is clipped to [from, to] and counted via ComputeWorkingDays.
func ComputeUnpaidLeaveDays(ctx context.Context, app *core.App, pool *pgxpool.Pool, userID int64, from, to time.Time) (float64, error) {
	codes := unpaidLeaveTypeCodes()
	if len(codes) == 0 || pool == nil {
		return 0, nil
	}
	if from.IsZero() && to.IsZero() {
		var total float64
		err := pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(working_days), 0)::double precision
			FROM hr_leaves.hr_leave_applications
			WHERE applied_by_id = $1 AND status = $2 AND leave_type = ANY($3::text[])`,
			userID, StatusApproved, codes).Scan(&total)
		return total, err
	}

	if !from.IsZero() && to.IsZero() {
		to = from
	}
	if from.IsZero() && !to.IsZero() {
		from = to
	}
	fromDate := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	toDate := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	if toDate.Before(fromDate) {
		return 0, fmt.Errorf("end date cannot be before start date")
	}

	rows, err := pool.Query(ctx, `
		SELECT leave_type, start_date, end_date, day_part
		FROM hr_leaves.hr_leave_applications
		WHERE applied_by_id = $1 AND status = $2 AND leave_type = ANY($3::text[])
		  AND end_date >= $4::date AND start_date <= $5::date`,
		userID, StatusApproved, codes, fromDate.Format("2006-01-02"), toDate.Format("2006-01-02"))
	if err != nil {
		return 0, err
	}
	type appRow struct {
		ltCode  string
		sd, ed  time.Time
		dayPart string
	}
	var apps []appRow
	for rows.Next() {
		var a appRow
		if err := rows.Scan(&a.ltCode, &a.sd, &a.ed, &a.dayPart); err != nil {
			rows.Close()
			return 0, err
		}
		apps = append(apps, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	var total float64
	for _, a := range apps {
		sd := time.Date(a.sd.Year(), a.sd.Month(), a.sd.Day(), 0, 0, 0, 0, time.UTC)
		ed := time.Date(a.ed.Year(), a.ed.Month(), a.ed.Day(), 0, 0, 0, 0, time.UTC)
		if sd.Before(fromDate) {
			sd = fromDate
		}
		if ed.After(toDate) {
			ed = toDate
		}
		if ed.Before(sd) {
			continue
		}
		lt, _ := GetLeaveType(a.ltCode)
		days, err := ComputeWorkingDays(ctx, app, pool, userID, sd, ed, a.dayPart, lt.SandwichWeekendsHolidays)
		if err != nil {
			return 0, err
		}
		total += days
	}
	return total, nil
}

// IsPrivilegeLeaveEligible reports whether an employee with probationEndDate
// has completed probation as of today (in loc). A nil probationEndDate is
// disallowed. Probation ends inclusively on probationEndDate, so privilege
// leave becomes available the following calendar day.
func IsPrivilegeLeaveEligible(probationEndDate *time.Time, now time.Time, loc *time.Location) bool {
	if probationEndDate == nil {
		return false
	}
	if loc == nil {
		loc, _ = time.LoadLocation(hr.DefaultLeaveTimezone)
		if loc == nil {
			loc = time.UTC
		}
	}
	nowLocal := now.In(loc)
	today := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, time.UTC)
	probEnd := time.Date(probationEndDate.Year(), probationEndDate.Month(), probationEndDate.Day(), 0, 0, 0, 0, time.UTC)
	return today.After(probEnd)
}

func loadEmployeeProbationEndDate(ctx context.Context, pool *pgxpool.Pool, userID int64) (*time.Time, error) {
	if pool == nil || userID <= 0 {
		return nil, nil
	}
	var probEnd *time.Time
	err := pool.QueryRow(ctx, `SELECT probation_end_date FROM hr.hr_employees WHERE user_id = $1 ORDER BY id LIMIT 1`, userID).Scan(&probEnd)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return probEnd, nil
}

func employeeLocation(ctx context.Context, app *core.App, pool *pgxpool.Pool, userID int64) *time.Location {
	if app != nil && userID > 0 {
		if fn, ok := app.GetItem[hrholidays.EffectiveScheduleFunc]("hr_holidays", "services", "effective_schedule"); ok && fn != nil {
			if sched, err := fn(ctx, userID); err == nil {
				return sched.Location()
			}
		}
	}
	if pool != nil {
		if prefs, err := hr.LoadLeaveCalcPreferences(ctx, pool); err == nil && strings.TrimSpace(prefs[0].Timezone) != "" {
			if loc, err := time.LoadLocation(strings.TrimSpace(prefs[0].Timezone)); err == nil {
				return loc
			}
		}
	}
	if loc, err := time.LoadLocation(hr.DefaultLeaveTimezone); err == nil {
		return loc
	}
	return time.UTC
}

func privilegeEligibilityError(probEnd *time.Time, now time.Time, loc *time.Location) string {
	if probEnd == nil {
		return "privilege leave is only available after the end of probation (probation end date is not set)"
	}
	if !IsPrivilegeLeaveEligible(probEnd, now, loc) {
		return fmt.Sprintf("privilege leave is only available after probation ends (%s)", probEnd.Format("2006-01-02"))
	}
	return ""
}

// FilterEligibleLeaveTypes returns active leave types that are not explicitly
// disabled for the employee, pass the privilege probation gate, and leave a
// non-negative balance for requestedDays (or have positive balance when
// requestedDays <= 0).
func FilterEligibleLeaveTypes(
	types []LeaveType,
	balances map[string]float64,
	disabledCodes map[string]bool,
	privilegeEligible bool,
	requestedDays float64,
) []LeaveType {
	out := make([]LeaveType, 0, len(types))
	for _, lt := range types {
		if !lt.IsActive {
			continue
		}
		if disabledCodes[lt.Code] {
			continue
		}
		if lt.Code == LeavePrivilege && !privilegeEligible {
			continue
		}
		if !lt.AllowNegativeBalance {
			bal := balances[lt.Code]
			if requestedDays > 0 {
				if bal-requestedDays < -1e-9 {
					continue
				}
			} else if bal <= 1e-9 {
				continue
			}
		}
		out = append(out, lt)
	}
	return out
}

func loadLeaveBalanceMap(ctx context.Context, pool *pgxpool.Pool, userID int64) (map[string]float64, error) {
	out := make(map[string]float64, len(LeaveTypes))
	if pool == nil || userID <= 0 {
		return out, nil
	}
	sums, err := LoadLeaveBalances(ctx, pool, userID)
	if err != nil {
		return nil, err
	}
	for _, s := range sums {
		out[s.Code] = s.Balance
	}
	return out, nil
}

func loadDisabledLeaveTypes(ctx context.Context, pool *pgxpool.Pool, userID int64) (map[string]bool, error) {
	out := make(map[string]bool)
	if pool == nil || userID <= 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `SELECT leave_type FROM hr_leaves.hr_employee_leave_allocations WHERE user_id = $1 AND enabled = false`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		out[code] = true
	}
	return out, rows.Err()
}

func computeEligibleLeaveTypes(
	ctx context.Context,
	app *core.App,
	pool *pgxpool.Pool,
	userID int64,
	startStr, endStr, dayPart string,
) ([]LeaveType, map[string]float64, float64, error) {
	if userID <= 0 {
		empty := map[string]float64{}
		return FilterEligibleLeaveTypes(LeaveTypes, empty, map[string]bool{}, false, 0), empty, 0, nil
	}
	balances, err := loadLeaveBalanceMap(ctx, pool, userID)
	if err != nil {
		return nil, nil, 0, err
	}
	disabled, err := loadDisabledLeaveTypes(ctx, pool, userID)
	if err != nil {
		return nil, nil, 0, err
	}
	probEnd, err := loadEmployeeProbationEndDate(ctx, pool, userID)
	if err != nil {
		return nil, nil, 0, err
	}
	privOK := IsPrivilegeLeaveEligible(probEnd, time.Now(), employeeLocation(ctx, app, pool, userID))

	var reqDays float64
	if strings.TrimSpace(startStr) != "" {
		if strings.TrimSpace(endStr) == "" {
			endStr = startStr
		}
		if strings.TrimSpace(dayPart) == "" {
			dayPart = DayPartFull
		}
		if sd, err1 := time.Parse("2006-01-02", strings.TrimSpace(startStr)); err1 == nil {
			if ed, err2 := time.Parse("2006-01-02", strings.TrimSpace(endStr)); err2 == nil && !ed.Before(sd) {
				if d, derr := ComputeWorkingDays(ctx, app, pool, userID, sd, ed, dayPart, false); derr == nil {
					reqDays = d
				}
			}
		}
	}

	// Evaluate sandwich-enabled types with their own working-day count if needed.
	out := make([]LeaveType, 0, len(LeaveTypes))
	for _, lt := range LeaveTypes {
		days := reqDays
		if lt.SandwichWeekendsHolidays && strings.TrimSpace(startStr) != "" {
			if strings.TrimSpace(endStr) == "" {
				endStr = startStr
			}
			if sd, err1 := time.Parse("2006-01-02", strings.TrimSpace(startStr)); err1 == nil {
				if ed, err2 := time.Parse("2006-01-02", strings.TrimSpace(endStr)); err2 == nil && !ed.Before(sd) {
					if d, derr := ComputeWorkingDays(ctx, app, pool, userID, sd, ed, dayPart, true); derr == nil {
						days = d
					}
				}
			}
		}
		out = append(out, FilterEligibleLeaveTypes([]LeaveType{lt}, balances, disabled, privOK, days)...)
	}
	return out, balances, reqDays, nil
}

func validateLeaveEligibility(
	ctx context.Context,
	app *core.App,
	pool *pgxpool.Pool,
	userID int64,
	lt LeaveType,
	workingDays float64,
) (string, error) {
	if !lt.IsActive {
		return "invalid leave type", nil
	}
	disabled, err := loadDisabledLeaveTypes(ctx, pool, userID)
	if err != nil {
		return "", err
	}
	if disabled[lt.Code] {
		return fmt.Sprintf("%s leave is disabled for this employee", lt.Name), nil
	}
	if lt.Code == LeavePrivilege {
		probEnd, err := loadEmployeeProbationEndDate(ctx, pool, userID)
		if err != nil {
			return "", err
		}
		if msg := privilegeEligibilityError(probEnd, time.Now(), employeeLocation(ctx, app, pool, userID)); msg != "" {
			return msg, nil
		}
	}
	if !lt.AllowNegativeBalance {
		balances, err := loadLeaveBalanceMap(ctx, pool, userID)
		if err != nil {
			return "", err
		}
		bal := balances[lt.Code]
		if bal-workingDays < -1e-9 {
			return fmt.Sprintf("insufficient %s leave balance (available: %s, requested: %s)", lt.Name, formatDays(bal), formatDays(workingDays)), nil
		}
	}
	return "", nil
}

// ComputeWorkingDays calculates the number of leave days consumed in [startDate, endDate]
// using hr_holidays.services.resolve_range when available.
func ComputeWorkingDays(
	ctx context.Context,
	app *core.App,
	pool *pgxpool.Pool,
	userID int64,
	startDate, endDate time.Time,
	dayPart string,
	sandwich bool,
) (float64, error) {
	if endDate.Before(startDate) {
		return 0, fmt.Errorf("end date cannot be before start date")
	}
	if dayPart == DayPartFirstHalf || dayPart == DayPartSecondHalf {
		if !startDate.Equal(endDate) {
			return 0, fmt.Errorf("half-day leave is only allowed for a single date")
		}
	}

	var days []hrholidays.ResolvedDay
	var err error
	if app != nil {
		if fn, ok := app.GetItem[hrholidays.ResolveRangeFunc]("hr_holidays", "services", "resolve_range"); ok && fn != nil {
			days, err = fn(ctx, userID, startDate, endDate)
		}
	}
	if days == nil && err == nil && pool != nil {
		days, err = hrholidays.ResolveRange(ctx, pool, userID, startDate, endDate)
	}
	if err != nil {
		return 0, err
	}

	var count float64
	if len(days) > 0 {
		for _, d := range days {
			if sandwich || d.IsWorkingDay {
				count += 1.0
			}
		}
	} else {
		for cur := startDate; !cur.After(endDate); cur = cur.AddDate(0, 0, 1) {
			count += 1.0
		}
	}

	if dayPart == DayPartFirstHalf || dayPart == DayPartSecondHalf {
		if count > 0 {
			return 0.5, nil
		}
		return 0, nil
	}
	return count, nil
}

func approveLeave(ctx context.Context, pool *pgxpool.Pool, appID, approverID int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var appliedBy int64
	var ltCode, status string
	var workingDays float64
	err = tx.QueryRow(ctx, `
		SELECT applied_by_id, leave_type, working_days::double precision, status
		FROM hr_leaves.hr_leave_applications
		WHERE id = $1 FOR UPDATE`, appID).
		Scan(&appliedBy, &ltCode, &workingDays, &status)
	if err != nil {
		return err
	}
	if status != StatusPending {
		return &hr.ValidationError{Msg: "leave application is not pending"}
	}
	lt, ok := GetLeaveType(ltCode)
	allowNeg := ok && lt.AllowNegativeBalance
	ltName := LeaveTypeName(ltCode)
	if !allowNeg {
		var bal float64
		if err := tx.QueryRow(ctx,
			`SELECT COALESCE(SUM(amount), 0)::double precision FROM hr_leaves.hr_leave_journal WHERE user_id = $1 AND leave_type = $2`,
			appliedBy, ltCode).Scan(&bal); err != nil {
			return err
		}
		if bal-workingDays < -1e-9 {
			return &hr.ValidationError{Msg: fmt.Sprintf("insufficient %s leave balance (available: %.1f, requested: %.1f)", ltName, bal, workingDays)}
		}
	}

	if _, err := tx.Exec(ctx,
		`UPDATE hr_leaves.hr_leave_applications
		 SET status = $2, decided_by_id = $3, decided_at = now(), decision_reason = NULL, updated_at = now()
		 WHERE id = $1`,
		appID, StatusApproved, approverID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO hr_leaves.hr_leave_journal (created_at, user_id, leave_type, application_id, datetime, amount, note)
		 VALUES (now(), $1, $2, $3, now(), $4, 'Leave approved')`,
		appliedBy, ltCode, appID, -workingDays); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func rejectLeave(ctx context.Context, pool *pgxpool.Pool, appID, rejectedBy int64, reason *string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM hr_leaves.hr_leave_applications WHERE id = $1 FOR UPDATE`, appID).Scan(&status); err != nil {
		return err
	}
	if status != StatusPending {
		return &hr.ValidationError{Msg: "leave application is not pending"}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE hr_leaves.hr_leave_applications
		 SET status = $2, decided_by_id = $3, decided_at = now(), decision_reason = $4, updated_at = now()
		 WHERE id = $1`,
		appID, StatusRejected, rejectedBy, reason); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func revokeLeaveDecision(ctx context.Context, pool *pgxpool.Pool, appID int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM hr_leaves.hr_leave_journal WHERE application_id = $1`, appID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE hr_leaves.hr_leave_applications
		 SET status = $2, decided_by_id = NULL, decided_at = NULL, decision_reason = NULL, updated_at = now()
		 WHERE id = $1`,
		appID, StatusPending); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// EmployeeLeaveAllocation holds optional per-employee overrides for one leave
// type in hr_leaves.hr_employee_leave_allocations. Nil fields inherit from the
// global default (hr.hr_leave_calc_preferences).
type EmployeeLeaveAllocation struct {
	UserID              int64
	LeaveType           string
	Enabled             *bool
	AccrualAmount       *float64
	ScheduleKind        *string
	ScheduleMonth       *int
	ScheduleDay         *string
	ConsecutiveRequired *int64
	MaxBalance          *float64
}

// EffectiveAccrualConfig is the resolved accrual configuration for one
// employee and leave type after combining hardcoded defaults, global
// hr.hr_leave_calc_preferences, and per-employee overrides.
type EffectiveAccrualConfig struct {
	LeaveType           LeaveType
	Enabled             bool
	AccrualAmount       float64
	ScheduleKind        string
	ScheduleMonth       *int
	ScheduleDay         string
	ConsecutiveRequired int64
	MaxBalance          *float64
	Timezone            string
}

// AllocatableLeaveTypes returns the leave types eligible for automatic accrual
// configuration (casual, sick, privilege).
func AllocatableLeaveTypes() []LeaveType {
	var out []LeaveType
	for _, lt := range LeaveTypes {
		if lt.IsActive && (lt.AccrualMode == AccrualPeriodic || lt.AccrualMode == AccrualAttendanceStreak) {
			out = append(out, lt)
		}
	}
	return out
}

// ResolveEffectiveAccrualConfig merges hardcoded LeaveType defaults, global
// hr.hr_leave_calc_preferences, and per-employee EmployeeLeaveAllocation overrides.
// AccrualNone and AccrualCompOff leave types are always disabled.
func ResolveEffectiveAccrualConfig(base LeaveType, globalPref *hr.LeaveCalcPreference, override *EmployeeLeaveAllocation) EffectiveAccrualConfig {
	cfg := EffectiveAccrualConfig{
		LeaveType:           base,
		Enabled:             base.IsActive,
		AccrualAmount:       base.AccrualAmount,
		ScheduleKind:        base.ScheduleKind,
		ScheduleMonth:       base.ScheduleMonth,
		ScheduleDay:         base.ScheduleDay,
		ConsecutiveRequired: base.ConsecutiveRequired,
		MaxBalance:          base.MaxBalance,
		Timezone:            hr.DefaultLeaveTimezone,
	}
	if base.AccrualMode != AccrualPeriodic && base.AccrualMode != AccrualAttendanceStreak {
		cfg.Enabled = false
		cfg.AccrualAmount = 0
		return cfg
	}

	if globalPref != nil {
		cfg.AccrualAmount = float64(globalPref.LeaveAllocated)
		if strings.TrimSpace(globalPref.ScheduleKind) != "" {
			cfg.ScheduleKind = strings.TrimSpace(globalPref.ScheduleKind)
		}
		if globalPref.Month != nil {
			m := *globalPref.Month
			cfg.ScheduleMonth = &m
		}
		if strings.TrimSpace(globalPref.DaySpec) != "" {
			cfg.ScheduleDay = strings.TrimSpace(globalPref.DaySpec)
		}
		cfg.ConsecutiveRequired = globalPref.ConsecutiveRequired
		if strings.TrimSpace(globalPref.Timezone) != "" {
			cfg.Timezone = strings.TrimSpace(globalPref.Timezone)
		}
	}

	if override != nil {
		if override.Enabled != nil {
			cfg.Enabled = *override.Enabled
		}
		if override.AccrualAmount != nil {
			cfg.AccrualAmount = *override.AccrualAmount
		}
		if override.ScheduleKind != nil && strings.TrimSpace(*override.ScheduleKind) != "" {
			cfg.ScheduleKind = strings.TrimSpace(*override.ScheduleKind)
		}
		if override.ScheduleMonth != nil {
			m := *override.ScheduleMonth
			cfg.ScheduleMonth = &m
		}
		if override.ScheduleDay != nil && strings.TrimSpace(*override.ScheduleDay) != "" {
			cfg.ScheduleDay = strings.TrimSpace(*override.ScheduleDay)
		}
		if override.ConsecutiveRequired != nil {
			cfg.ConsecutiveRequired = *override.ConsecutiveRequired
		}
		if override.MaxBalance != nil {
			mb := *override.MaxBalance
			cfg.MaxBalance = &mb
		}
	}
	if cfg.ScheduleKind == "" {
		cfg.ScheduleKind = "monthly"
	}
	if cfg.ScheduleDay == "" {
		cfg.ScheduleDay = "1"
	}
	return cfg
}

// LoadEmployeeLeaveAllocations returns per-employee overrides keyed by leave type code.
func LoadEmployeeLeaveAllocations(ctx context.Context, pool *pgxpool.Pool, userID int64) (map[string]EmployeeLeaveAllocation, error) {
	rows, err := pool.Query(ctx, `
		SELECT user_id, leave_type, enabled, accrual_amount::double precision,
		       schedule_kind, schedule_month, schedule_day, consecutive_required, max_balance::double precision
		FROM hr_leaves.hr_employee_leave_allocations
		WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]EmployeeLeaveAllocation)
	for rows.Next() {
		var a EmployeeLeaveAllocation
		if err := rows.Scan(&a.UserID, &a.LeaveType, &a.Enabled, &a.AccrualAmount,
			&a.ScheduleKind, &a.ScheduleMonth, &a.ScheduleDay, &a.ConsecutiveRequired, &a.MaxBalance); err != nil {
			return nil, err
		}
		out[a.LeaveType] = a
	}
	return out, rows.Err()
}

// LoadAllEmployeeLeaveAllocations returns all overrides indexed by user_id then leave_type.
func LoadAllEmployeeLeaveAllocations(ctx context.Context, pool *pgxpool.Pool) (map[int64]map[string]EmployeeLeaveAllocation, error) {
	rows, err := pool.Query(ctx, `
		SELECT user_id, leave_type, enabled, accrual_amount::double precision,
		       schedule_kind, schedule_month, schedule_day, consecutive_required, max_balance::double precision
		FROM hr_leaves.hr_employee_leave_allocations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]map[string]EmployeeLeaveAllocation)
	for rows.Next() {
		var a EmployeeLeaveAllocation
		if err := rows.Scan(&a.UserID, &a.LeaveType, &a.Enabled, &a.AccrualAmount,
			&a.ScheduleKind, &a.ScheduleMonth, &a.ScheduleDay, &a.ConsecutiveRequired, &a.MaxBalance); err != nil {
			return nil, err
		}
		if out[a.UserID] == nil {
			out[a.UserID] = make(map[string]EmployeeLeaveAllocation)
		}
		out[a.UserID][a.LeaveType] = a
	}
	return out, rows.Err()
}

// SaveEmployeeLeaveAllocation validates and persists (or removes, when all
// override fields are nil) one per-employee allocation override row.
func SaveEmployeeLeaveAllocation(ctx context.Context, pool *pgxpool.Pool, a EmployeeLeaveAllocation) error {
	lt, ok := GetLeaveType(a.LeaveType)
	if !ok || (lt.AccrualMode != AccrualPeriodic && lt.AccrualMode != AccrualAttendanceStreak) {
		return &hr.ValidationError{Msg: fmt.Sprintf("leave type %q does not support automatic allocation", a.LeaveType)}
	}
	if a.AccrualAmount != nil && *a.AccrualAmount < 0 {
		return &hr.ValidationError{Msg: fmt.Sprintf("%s: accrual amount must be at least 0", lt.Name)}
	}
	if a.ConsecutiveRequired != nil && *a.ConsecutiveRequired < 0 {
		return &hr.ValidationError{Msg: fmt.Sprintf("%s: consecutive days must be at least 0", lt.Name)}
	}
	if a.MaxBalance != nil && *a.MaxBalance < 0 {
		return &hr.ValidationError{Msg: fmt.Sprintf("%s: max balance must be at least 0", lt.Name)}
	}
	if a.ScheduleKind != nil {
		sk := strings.TrimSpace(*a.ScheduleKind)
		if sk == "" {
			a.ScheduleKind = nil
		} else {
			if _, err := hr.ParseScheduleKind(sk); err != nil {
				return &hr.ValidationError{Msg: fmt.Sprintf("%s: %s", lt.Name, err.Error())}
			}
			a.ScheduleKind = &sk
		}
	}
	if a.ScheduleMonth != nil && (*a.ScheduleMonth < 1 || *a.ScheduleMonth > 12) {
		return &hr.ValidationError{Msg: fmt.Sprintf("%s: month must be 1–12", lt.Name)}
	}
	if a.ScheduleDay != nil {
		ds := strings.TrimSpace(*a.ScheduleDay)
		if ds == "" {
			a.ScheduleDay = nil
		} else {
			if _, err := hr.ParseDaySpec(ds); err != nil {
				return &hr.ValidationError{Msg: fmt.Sprintf("%s: %s", lt.Name, err.Error())}
			}
			a.ScheduleDay = &ds
		}
	}

	allNil := a.Enabled == nil && a.AccrualAmount == nil && a.ScheduleKind == nil &&
		a.ScheduleMonth == nil && a.ScheduleDay == nil && a.ConsecutiveRequired == nil && a.MaxBalance == nil
	if allNil {
		_, err := pool.Exec(ctx, `DELETE FROM hr_leaves.hr_employee_leave_allocations WHERE user_id = $1 AND leave_type = $2`, a.UserID, a.LeaveType)
		return err
	}

	_, err := pool.Exec(ctx, `
		INSERT INTO hr_leaves.hr_employee_leave_allocations
		(created_at, updated_at, user_id, leave_type, enabled, accrual_amount, schedule_kind, schedule_month, schedule_day, consecutive_required, max_balance)
		VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (user_id, leave_type) DO UPDATE SET
			enabled = EXCLUDED.enabled,
			accrual_amount = EXCLUDED.accrual_amount,
			schedule_kind = EXCLUDED.schedule_kind,
			schedule_month = EXCLUDED.schedule_month,
			schedule_day = EXCLUDED.schedule_day,
			consecutive_required = EXCLUDED.consecutive_required,
			max_balance = EXCLUDED.max_balance,
			updated_at = now()`,
		a.UserID, a.LeaveType, a.Enabled, a.AccrualAmount, a.ScheduleKind, a.ScheduleMonth, a.ScheduleDay, a.ConsecutiveRequired, a.MaxBalance)
	return err
}

func loadGlobalLeavePrefsByCode(ctx context.Context, pool *pgxpool.Pool) map[string]*hr.LeaveCalcPreference {
	out := make(map[string]*hr.LeaveCalcPreference)
	if pool == nil {
		return out
	}
	prefs, err := hr.LoadLeaveCalcPreferences(ctx, pool)
	if err != nil {
		log.Printf("hr_leaves: failed to load hr.hr_leave_calc_preferences: %v", err)
		return out
	}
	for i := range prefs {
		p := prefs[i]
		if p.LeaveType != "" {
			out[p.LeaveType] = &p
		}
	}
	return out
}

// EvaluateAccruals runs periodic and attendance-streak leave accruals using
// global defaults from hr.hr_leave_calc_preferences merged with per-employee
// overrides in hr_leaves.hr_employee_leave_allocations. Periodic accruals are
// evaluated on a monthly basis (yearly amounts are divided by 12 and rounded to
// 2 decimal places), backfilling elapsed months in the current accrual year up
// to today while respecting each employee's date_of_joining (the joining month
// only counts when joined on the 1st). Periodic runs are tracked per
// (user_id, leave_type, period_key) in hr_leaves.hr_leave_employee_accrual_runs.
// Privilege leave accrual runs regardless of probation_end_date; approved
// leaves (including LWP) break attendance streaks.
func EvaluateAccruals(ctx context.Context, app *core.App, pool *pgxpool.Pool, now time.Time) error {
	return evaluateAccruals(ctx, app, pool, nil, now)
}

func allocatableLeaveTypeCodes() []string {
	lts := AllocatableLeaveTypes()
	codes := make([]string, 0, len(lts))
	for _, lt := range lts {
		codes = append(codes, lt.Code)
	}
	return codes
}

// RecalculateLeaveJournal removes auto-accrued journal entries (Periodic
// accrual and Attendance streak accrual) for allocatable leave types along
// with their accrual-run and attendance-use tracking rows for targetUserID
// (or all employees when targetUserID is nil), leaving approved-leave debits,
// comp-off credits, and manual/migrated entries intact. It then re-runs
// accrual evaluation for that scope.
func RecalculateLeaveJournal(ctx context.Context, app *core.App, pool *pgxpool.Pool, targetUserID *int64, now time.Time) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	codes := allocatableLeaveTypeCodes()
	if targetUserID != nil {
		if _, err := tx.Exec(ctx, `
			DELETE FROM hr_leaves.hr_leave_journal
			WHERE user_id = $1
			  AND application_id IS NULL
			  AND leave_type = ANY($2::text[])
			  AND (note LIKE 'Periodic accrual%' OR note = 'Attendance streak accrual')`,
			*targetUserID, codes); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM hr_leaves.hr_leave_employee_accrual_runs WHERE user_id = $1`, *targetUserID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM hr_leaves.hr_leave_attendance_uses WHERE user_id = $1`, *targetUserID); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(ctx, `
			DELETE FROM hr_leaves.hr_leave_journal
			WHERE application_id IS NULL
			  AND leave_type = ANY($1::text[])
			  AND (note LIKE 'Periodic accrual%' OR note = 'Attendance streak accrual')`,
			codes); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM hr_leaves.hr_leave_employee_accrual_runs`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM hr_leaves.hr_leave_attendance_uses`); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return evaluateAccruals(ctx, app, pool, targetUserID, now)
}

func evaluateAccruals(ctx context.Context, app *core.App, pool *pgxpool.Pool, filterUserID *int64, now time.Time) error {
	var resolveRange hrholidays.ResolveRangeFunc
	if app != nil {
		resolveRange, _ = app.GetItem[hrholidays.ResolveRangeFunc]("hr_holidays", "services", "resolve_range")
	}
	if resolveRange == nil {
		resolveRange = func(c context.Context, uid int64, f, t time.Time) ([]hrholidays.ResolvedDay, error) {
			return hrholidays.ResolveRange(c, pool, uid, f, t)
		}
	}

	var empRows pgx.Rows
	var err error
	if filterUserID != nil {
		empRows, err = pool.Query(ctx, `SELECT user_id, date_of_joining FROM hr.hr_employees WHERE user_id = $1 ORDER BY id`, *filterUserID)
	} else {
		empRows, err = pool.Query(ctx, `SELECT user_id, date_of_joining FROM hr.hr_employees ORDER BY id`)
	}
	if err != nil {
		return err
	}
	type empEntry struct {
		userID        int64
		dateOfJoining *time.Time
	}
	var employees []empEntry
	seen := map[int64]bool{}
	for empRows.Next() {
		var uid int64
		var doj *time.Time
		if err := empRows.Scan(&uid, &doj); err == nil && !seen[uid] {
			seen[uid] = true
			employees = append(employees, empEntry{userID: uid, dateOfJoining: doj})
		}
	}
	empRows.Close()
	if err := empRows.Err(); err != nil {
		return err
	}

	globalPrefs := loadGlobalLeavePrefsByCode(ctx, pool)
	overridesByUser, err := LoadAllEmployeeLeaveAllocations(ctx, pool)
	if err != nil {
		log.Printf("hr_leaves: failed to load employee leave allocations: %v", err)
		overridesByUser = map[int64]map[string]EmployeeLeaveAllocation{}
	}

	for _, emp := range employees {
		userOverrides := overridesByUser[emp.userID]
		for _, lt := range AllocatableLeaveTypes() {
			var ov *EmployeeLeaveAllocation
			if userOverrides != nil {
				if found, ok := userOverrides[lt.Code]; ok {
					cp := found
					ov = &cp
				}
			}
			eff := ResolveEffectiveAccrualConfig(lt, globalPrefs[lt.Code], ov)
			if !eff.Enabled || eff.AccrualAmount <= 0 {
				continue
			}
			switch lt.AccrualMode {
			case AccrualPeriodic:
				if err := evaluatePeriodicAccrualForUser(ctx, pool, emp.userID, emp.dateOfJoining, eff, now); err != nil {
					log.Printf("hr_leaves: periodic accrual (user=%d, %s) failed: %v", emp.userID, lt.Code, err)
				}
			case AccrualAttendanceStreak:
				if eff.ConsecutiveRequired > 0 {
					if err := evaluateStreakAccrualForUser(ctx, pool, resolveRange, emp.userID, eff, now); err != nil {
						log.Printf("hr_leaves: streak accrual (user=%d, %s) failed: %v", emp.userID, lt.Code, err)
					}
				}
			}
		}
	}
	return nil
}

// PeriodicAccrualPeriod describes one monthly accrual grant that is due.
type PeriodicAccrualPeriod struct {
	Key    string
	Amount float64
	Year   int
	Month  time.Month
}

func roundTo2(v float64) float64 {
	return math.Round(v*100) / 100
}

// MonthlyAccrualRate returns the per-month leave accrual rate rounded to the
// nearest 0.01 day. Yearly allocations are divided by 12 so leaves are scaled
// down to a monthly basis rather than credited as an annual lump sum.
func MonthlyAccrualRate(eff EffectiveAccrualConfig) float64 {
	if !eff.Enabled || eff.AccrualAmount <= 0 {
		return 0
	}
	if eff.ScheduleKind == hr.ScheduleYearly {
		return roundTo2(eff.AccrualAmount / 12.0)
	}
	return roundTo2(eff.AccrualAmount)
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

type yearMonth struct {
	Year  int
	Month time.Month
}

func (ym yearMonth) after(other yearMonth) bool {
	if ym.Year != other.Year {
		return ym.Year > other.Year
	}
	return ym.Month > other.Month
}

func (ym yearMonth) next() yearMonth {
	if ym.Month == time.December {
		return yearMonth{Year: ym.Year + 1, Month: time.January}
	}
	return yearMonth{Year: ym.Year, Month: ym.Month + 1}
}

func accrualYearStartYM(eff EffectiveAccrualConfig, today hr.CivilDate) yearMonth {
	startMonth := time.January
	if eff.ScheduleKind == hr.ScheduleYearly && eff.ScheduleMonth != nil && *eff.ScheduleMonth >= 1 && *eff.ScheduleMonth <= 12 {
		startMonth = time.Month(*eff.ScheduleMonth)
	}
	if today.Month < startMonth {
		return yearMonth{Year: today.Year - 1, Month: startMonth}
	}
	return yearMonth{Year: today.Year, Month: startMonth}
}

func firstEligibleYM(dateOfJoining *time.Time) (yearMonth, bool) {
	if dateOfJoining == nil {
		return yearMonth{}, false
	}
	ym := yearMonth{Year: dateOfJoining.Year(), Month: dateOfJoining.Month()}
	if dateOfJoining.Day() > 1 {
		ym = ym.next()
	}
	return ym, true
}

func scheduledDayForMonth(year int, month time.Month, daySpec hr.DaySpec, clamp bool) (hr.CivilDate, bool) {
	last := daysInMonth(year, month)
	if daySpec.IsLast {
		return hr.CivilDate{Year: year, Month: month, Day: last}, true
	}
	day := int(daySpec.Day)
	if day < 1 {
		return hr.CivilDate{}, false
	}
	if day > last {
		if !clamp {
			return hr.CivilDate{}, false
		}
		day = last
	}
	return hr.CivilDate{Year: year, Month: month, Day: day}, true
}

// DuePeriodicPeriods returns all monthly accrual periods due in the current
// accrual year up through today, along with the accrual year's starting year.
// When dateOfJoining is set, future joiners receive none, and the joining month
// only counts when the employee joined on the 1st.
func DuePeriodicPeriods(eff EffectiveAccrualConfig, dateOfJoining *time.Time, today hr.CivilDate) ([]PeriodicAccrualPeriod, int, error) {
	rate := MonthlyAccrualRate(eff)
	if rate <= 0 {
		return nil, 0, nil
	}
	m := 1
	if eff.ScheduleMonth != nil {
		m = *eff.ScheduleMonth
	}
	sched, err := hr.ScheduleFromRow(eff.ScheduleKind, &m, eff.ScheduleDay)
	if err != nil {
		return nil, 0, err
	}

	yearStart := accrualYearStartYM(eff, today)
	startYM := yearStart
	if dateOfJoining != nil {
		joinDate := hr.CivilDate{Year: dateOfJoining.Year(), Month: dateOfJoining.Month(), Day: dateOfJoining.Day()}
		if joinDate.After(today) {
			return nil, yearStart.Year, nil
		}
		if elig, ok := firstEligibleYM(dateOfJoining); ok && elig.after(startYM) {
			startYM = elig
		}
	}

	endYM := yearMonth{Year: today.Year, Month: today.Month}
	if startYM.after(endYM) {
		return nil, yearStart.Year, nil
	}

	clamp := eff.ScheduleKind == hr.ScheduleYearly
	var out []PeriodicAccrualPeriod
	for cur := startYM; !cur.after(endYM); cur = cur.next() {
		schedDay, ok := scheduledDayForMonth(cur.Year, cur.Month, sched.Day, clamp)
		if !ok || today.Before(schedDay) {
			continue
		}
		out = append(out, PeriodicAccrualPeriod{
			Key:    fmt.Sprintf("monthly:%04d-%02d", cur.Year, int(cur.Month)),
			Amount: rate,
			Year:   cur.Year,
			Month:  cur.Month,
		})
	}
	return out, yearStart.Year, nil
}

func evaluatePeriodicAccrualForUser(ctx context.Context, pool *pgxpool.Pool, uid int64, dateOfJoining *time.Time, eff EffectiveAccrualConfig, now time.Time) error {
	loc, err := time.LoadLocation(eff.Timezone)
	if err != nil {
		loc, _ = time.LoadLocation(hr.DefaultLeaveTimezone)
		if loc == nil {
			loc = time.UTC
		}
	}
	nowLocal := now.In(loc)
	today := hr.CivilDate{Year: nowLocal.Year(), Month: nowLocal.Month(), Day: nowLocal.Day()}
	periods, accrualYear, err := DuePeriodicPeriods(eff, dateOfJoining, today)
	if err != nil || len(periods) == 0 {
		return err
	}

	runRows, err := pool.Query(ctx,
		`SELECT period_key FROM hr_leaves.hr_leave_employee_accrual_runs WHERE user_id = $1 AND leave_type = $2`,
		uid, eff.LeaveType.Code)
	if err != nil {
		return err
	}
	recorded := map[string]bool{}
	for runRows.Next() {
		var key string
		if err := runRows.Scan(&key); err == nil {
			recorded[key] = true
		}
	}
	runRows.Close()
	if err := runRows.Err(); err != nil {
		return err
	}

	// Skip if an earlier lump-sum yearly run already credited this accrual year.
	if recorded[fmt.Sprintf("yearly:%04d", accrualYear)] {
		return nil
	}

	for _, p := range periods {
		if recorded[p.Key] {
			continue
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx,
			`INSERT INTO hr_leaves.hr_leave_employee_accrual_runs (created_at, user_id, leave_type, period_key)
			 VALUES (now(), $1, $2, $3) ON CONFLICT (user_id, leave_type, period_key) DO NOTHING`,
			uid, eff.LeaveType.Code, p.Key)
		if err != nil {
			tx.Rollback(ctx)
			return err
		}
		if tag.RowsAffected() == 0 {
			if err := tx.Commit(ctx); err != nil {
				return err
			}
			continue
		}
		amt := cappedAccrualAmount(ctx, tx, uid, eff.LeaveType.Code, p.Amount, eff.MaxBalance)
		if amt > 0 {
			note := "Periodic accrual (" + p.Key + ")"
			if eff.ScheduleKind == hr.ScheduleYearly {
				note = fmt.Sprintf("Periodic accrual (%s, %s/yr scaled)", p.Key, formatDays(eff.AccrualAmount))
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO hr_leaves.hr_leave_journal (created_at, user_id, leave_type, datetime, amount, note)
				 VALUES (now(), $1, $2, $3, $4, $5)`,
				uid, eff.LeaveType.Code, now, amt, note); err != nil {
				tx.Rollback(ctx)
				return err
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

func evaluateStreakAccrualForUser(ctx context.Context, pool *pgxpool.Pool, resolveRange hrholidays.ResolveRangeFunc, uid int64, eff EffectiveAccrualConfig, now time.Time) error {
	loc, err := time.LoadLocation(eff.Timezone)
	if err != nil {
		loc, _ = time.LoadLocation(hr.DefaultLeaveTimezone)
		if loc == nil {
			loc = time.UTC
		}
	}
	todayLocal := now.In(loc)
	todayStart := time.Date(todayLocal.Year(), todayLocal.Month(), todayLocal.Day(), 0, 0, 0, 0, loc)

	var maxUsed *time.Time
	_ = pool.QueryRow(ctx, `SELECT MAX(attendance_date) FROM hr_leaves.hr_leave_attendance_uses WHERE user_id = $1 AND leave_type = $2`, uid, eff.LeaveType.Code).Scan(&maxUsed)

	attRows, err := pool.Query(ctx, `SELECT started_at FROM hr.hr_attendances WHERE user_id = $1 AND ended_at IS NOT NULL ORDER BY started_at`, uid)
	if err != nil {
		return err
	}
	closed := map[string]bool{}
	var minDate time.Time
	for attRows.Next() {
		var s time.Time
		if err := attRows.Scan(&s); err == nil {
			d := s.In(loc)
			day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
			if day.Before(todayStart) {
				closed[day.Format("2006-01-02")] = true
				if minDate.IsZero() || day.Before(minDate) {
					minDate = day
				}
			}
		}
	}
	attRows.Close()
	if len(closed) == 0 {
		return nil
	}
	startDay := minDate
	if maxUsed != nil {
		u := time.Date(maxUsed.Year(), maxUsed.Month(), maxUsed.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
		if u.After(startDay) {
			startDay = u
		}
	}
	if !startDay.Before(todayStart) {
		return nil
	}

	resolved, err := resolveRange(ctx, uid, startDay, todayStart.AddDate(0, 0, -1))
	if err != nil {
		return err
	}

	// Collect all approved leave dates (including LWP) for user.
	appRows, err := pool.Query(ctx,
		`SELECT start_date, end_date FROM hr_leaves.hr_leave_applications WHERE applied_by_id = $1 AND status = $2`,
		uid, StatusApproved)
	if err != nil {
		return err
	}
	approvedDates := map[string]bool{}
	for appRows.Next() {
		var sd, ed time.Time
		if err := appRows.Scan(&sd, &ed); err == nil {
			for cur := sd; !cur.After(ed); cur = cur.AddDate(0, 0, 1) {
				approvedDates[cur.Format("2006-01-02")] = true
			}
		}
	}
	appRows.Close()

	var streak []string
	var chunks [][]string
	for _, r := range resolved {
		if !r.IsWorkingDay {
			continue
		}
		if closed[r.DateKey] && !approvedDates[r.DateKey] {
			streak = append(streak, r.DateKey)
			if int64(len(streak)) == eff.ConsecutiveRequired {
				chunks = append(chunks, streak)
				streak = nil
			}
		} else {
			streak = nil
		}
	}

	for _, chunk := range chunks {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		for _, dk := range chunk {
			if _, err := tx.Exec(ctx,
				`INSERT INTO hr_leaves.hr_leave_attendance_uses (created_at, user_id, leave_type, attendance_date)
				 VALUES (now(), $1, $2, $3::date) ON CONFLICT DO NOTHING`,
				uid, eff.LeaveType.Code, dk); err != nil {
				tx.Rollback(ctx)
				return err
			}
		}
		amt := cappedAccrualAmount(ctx, tx, uid, eff.LeaveType.Code, eff.AccrualAmount, eff.MaxBalance)
		if amt > 0 {
			if _, err := tx.Exec(ctx,
				`INSERT INTO hr_leaves.hr_leave_journal (created_at, user_id, leave_type, datetime, amount, note)
				 VALUES (now(), $1, $2, $3, $4, 'Attendance streak accrual')`,
				uid, eff.LeaveType.Code, now, amt); err != nil {
				tx.Rollback(ctx)
				return err
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

// cappedAccrualAmount clamps accrualAmount so the user's balance does not
// exceed maxBalance when a cap is configured.
func cappedAccrualAmount(ctx context.Context, tx pgx.Tx, userID int64, leaveCode string, accrualAmount float64, maxBalance *float64) float64 {
	if maxBalance == nil {
		return accrualAmount
	}
	var bal float64
	_ = tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0)::double precision FROM hr_leaves.hr_leave_journal WHERE user_id = $1 AND leave_type = $2`, userID, leaveCode).Scan(&bal)
	room := *maxBalance - bal
	if room <= 0 {
		return 0
	}
	return roundTo2(math.Min(accrualAmount, room))
}

func formatDays(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}
