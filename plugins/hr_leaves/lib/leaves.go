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
		AllowNegativeBalance: true,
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
		AllowNegativeBalance: true,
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
		AllowNegativeBalance: true,
		AllowHalfDay:         true,
		AccrualMode:          AccrualAttendanceStreak,
		ScheduleKind:         "monthly",
		ScheduleMonth:        intPtr(1),
		ScheduleDay:          "1",
	},
	{
		Code:                 "co",
		Name:                 "Comp-Off (CO)",
		IsActive:             true,
		IsPaid:               true,
		AllowNegativeBalance: true,
		AllowHalfDay:         true,
		AccrualMode:          AccrualCompOff,
		ScheduleKind:         "monthly",
		ScheduleMonth:        intPtr(1),
		ScheduleDay:          "1",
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
	rows, err := pool.Query(ctx, `
		SELECT leave_type,
			COALESCE(SUM(CASE WHEN amount > 0 THEN amount ELSE 0 END), 0)::double precision,
			COALESCE(SUM(CASE WHEN amount < 0 THEN -amount ELSE 0 END), 0)::double precision,
			COALESCE(SUM(amount), 0)::double precision
		FROM hr_leaves.hr_leave_journal
		WHERE user_id = $1
		GROUP BY leave_type`, userID)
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
		out = append(out, s)
	}
	return out, nil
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

// EvaluateAccruals runs periodic and attendance-streak leave accruals using hr_holidays.ResolveRange.
func EvaluateAccruals(ctx context.Context, app *core.App, pool *pgxpool.Pool, now time.Time) error {
	var resolveRange hrholidays.ResolveRangeFunc
	if app != nil {
		resolveRange, _ = app.GetItem[hrholidays.ResolveRangeFunc]("hr_holidays", "services", "resolve_range")
	}
	if resolveRange == nil {
		resolveRange = func(c context.Context, uid int64, f, t time.Time) ([]hrholidays.ResolvedDay, error) {
			return hrholidays.ResolveRange(c, pool, uid, f, t)
		}
	}

	empRows, err := pool.Query(ctx, `SELECT user_id FROM hr.hr_employees`)
	if err != nil {
		return err
	}
	var empIDs []int64
	for empRows.Next() {
		var uid int64
		if err := empRows.Scan(&uid); err == nil {
			empIDs = append(empIDs, uid)
		}
	}
	empRows.Close()

	for _, lt := range LeaveTypes {
		if !lt.IsActive || lt.AccrualAmount <= 0 {
			continue
		}
		switch lt.AccrualMode {
		case AccrualPeriodic:
			if err := evaluatePeriodicAccrual(ctx, pool, lt, empIDs, now); err != nil {
				log.Printf("hr_leaves: periodic accrual (%s) failed: %v", lt.Code, err)
			}
		case AccrualAttendanceStreak:
			if lt.ConsecutiveRequired > 0 {
				if err := evaluateStreakAccrual(ctx, pool, resolveRange, lt, empIDs, now); err != nil {
					log.Printf("hr_leaves: streak accrual (%s) failed: %v", lt.Code, err)
				}
			}
		}
	}
	return nil
}

func evaluatePeriodicAccrual(ctx context.Context, pool *pgxpool.Pool, lt LeaveType, empIDs []int64, now time.Time) error {
	m := 1
	if lt.ScheduleMonth != nil {
		m = *lt.ScheduleMonth
	}
	sched, err := hr.ScheduleFromRow(lt.ScheduleKind, &m, lt.ScheduleDay)
	if err != nil {
		return err
	}
	loc, _ := time.LoadLocation("Asia/Kolkata")
	today := hr.CivilDate{Year: now.In(loc).Year(), Month: now.In(loc).Month(), Day: now.In(loc).Day()}
	period, due := hr.DuePeriod(sched, today)
	if !due {
		return nil
	}
	var already int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM hr_leaves.hr_leave_accrual_runs WHERE leave_type = $1 AND period_key = $2`, lt.Code, period).Scan(&already); err != nil {
		return err
	}
	if already > 0 {
		return nil
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, uid := range empIDs {
		amt := cappedAccrualAmount(ctx, tx, uid, lt)
		if amt <= 0 {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO hr_leaves.hr_leave_journal (created_at, user_id, leave_type, datetime, amount, note)
			 VALUES (now(), $1, $2, $3, $4, $5)`,
			uid, lt.Code, now, amt, "Periodic accrual ("+period+")"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO hr_leaves.hr_leave_accrual_runs (created_at, leave_type, period_key) VALUES (now(), $1, $2) ON CONFLICT DO NOTHING`,
		lt.Code, period); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func evaluateStreakAccrual(ctx context.Context, pool *pgxpool.Pool, resolveRange hrholidays.ResolveRangeFunc, lt LeaveType, empIDs []int64, now time.Time) error {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	todayLocal := now.In(loc)
	todayStart := time.Date(todayLocal.Year(), todayLocal.Month(), todayLocal.Day(), 0, 0, 0, 0, loc)

	for _, uid := range empIDs {
		var maxUsed *time.Time
		_ = pool.QueryRow(ctx, `SELECT MAX(attendance_date) FROM hr_leaves.hr_leave_attendance_uses WHERE user_id = $1 AND leave_type = $2`, uid, lt.Code).Scan(&maxUsed)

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
			continue
		}
		startDay := minDate
		if maxUsed != nil {
			u := time.Date(maxUsed.Year(), maxUsed.Month(), maxUsed.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
			if u.After(startDay) {
				startDay = u
			}
		}
		if !startDay.Before(todayStart) {
			continue
		}

		resolved, err := resolveRange(ctx, uid, startDay, todayStart.AddDate(0, 0, -1))
		if err != nil {
			return err
		}

		// Collect approved leave dates for user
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
				if int64(len(streak)) == lt.ConsecutiveRequired {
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
					uid, lt.Code, dk); err != nil {
					tx.Rollback(ctx)
					return err
				}
			}
			amt := cappedAccrualAmount(ctx, tx, uid, lt)
			if amt > 0 {
				if _, err := tx.Exec(ctx,
					`INSERT INTO hr_leaves.hr_leave_journal (created_at, user_id, leave_type, datetime, amount, note)
					 VALUES (now(), $1, $2, $3, $4, 'Attendance streak accrual')`,
					uid, lt.Code, now, amt); err != nil {
					tx.Rollback(ctx)
					return err
				}
			}
			if err := tx.Commit(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

// cappedAccrualAmount clamps lt.AccrualAmount so the user's balance does not
// exceed lt.MaxBalance when a cap is configured.
func cappedAccrualAmount(ctx context.Context, tx pgx.Tx, userID int64, lt LeaveType) float64 {
	if lt.MaxBalance == nil {
		return lt.AccrualAmount
	}
	var bal float64
	_ = tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0)::double precision FROM hr_leaves.hr_leave_journal WHERE user_id = $1 AND leave_type = $2`, userID, lt.Code).Scan(&bal)
	room := *lt.MaxBalance - bal
	if room <= 0 {
		return 0
	}
	return math.Min(lt.AccrualAmount, room)
}

func formatDays(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}
