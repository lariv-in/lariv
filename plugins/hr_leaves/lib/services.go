package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func clampLimit(limit int) int {
	if limit <= 0 {
		return 20
	}
	if limit > 50 {
		return 50
	}
	return limit
}

const leaveAppCols = `id, created_at, updated_at, applied_by_id, leave_type, start_date, end_date, day_part, working_days::double precision, COALESCE(reason,''), status, decided_by_id, decided_at, decision_reason`

func scanLeaveApp(row pgx.Row) (LeaveApplication, error) {
	var a LeaveApplication
	err := row.Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt, &a.AppliedByID, &a.LeaveType, &a.StartDate, &a.EndDate,
		&a.DayPart, &a.WorkingDays, &a.Reason, &a.Status, &a.DecidedByID, &a.DecidedAt, &a.DecisionReason)
	return a, err
}

func getLeaveApplication(ctx context.Context, pool *pgxpool.Pool, id int64) (LeaveApplication, bool, error) {
	a, err := scanLeaveApp(pool.QueryRow(ctx, `SELECT `+leaveAppCols+` FROM hr_leaves.hr_leave_applications WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return LeaveApplication{}, false, nil
	}
	if err != nil {
		return LeaveApplication{}, false, err
	}
	return a, true, nil
}

func searchLeaveApplications(ctx context.Context, pool *pgxpool.Pool, filter LeaveApplicationFilter) ([]LeaveApplication, error) {
	limit := clampLimit(filter.Limit)
	var conds []string
	var args []any
	if filter.AppliedByID > 0 {
		args = append(args, filter.AppliedByID)
		conds = append(conds, fmt.Sprintf("applied_by_id = $%d", len(args)))
	}
	if lt := strings.TrimSpace(filter.LeaveType); lt != "" {
		args = append(args, lt)
		conds = append(conds, fmt.Sprintf("leave_type = $%d", len(args)))
	}
	if st := strings.TrimSpace(filter.Status); st != "" {
		args = append(args, st)
		conds = append(conds, fmt.Sprintf("status = $%d", len(args)))
	}
	if filter.From != nil && !filter.From.IsZero() {
		args = append(args, filter.From.Format("2006-01-02"))
		conds = append(conds, fmt.Sprintf("end_date >= $%d::date", len(args)))
	}
	if filter.To != nil && !filter.To.IsZero() {
		args = append(args, filter.To.Format("2006-01-02"))
		conds = append(conds, fmt.Sprintf("start_date <= $%d::date", len(args)))
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		args = append(args, pgdb.LikePattern(q))
		conds = append(conds, fmt.Sprintf("(LOWER(COALESCE(reason,'')) LIKE $%d OR LOWER(leave_type) LIKE $%d)", len(args), len(args)))
	}
	sql := `SELECT ` + leaveAppCols + ` FROM hr_leaves.hr_leave_applications`
	if len(conds) > 0 {
		sql += ` WHERE ` + strings.Join(conds, " AND ")
	}
	args = append(args, limit)
	sql += fmt.Sprintf(` ORDER BY start_date DESC, id DESC LIMIT $%d`, len(args))
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LeaveApplication
	for rows.Next() {
		a, err := scanLeaveApp(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func validateLeaveApplicationWrite(ctx context.Context, app *core.App, pool *pgxpool.Pool, input LeaveApplicationWrite) (LeaveType, float64, error) {
	if input.AppliedByID <= 0 {
		return LeaveType{}, 0, &hr.ValidationError{Msg: "applied_by_id must be a positive integer"}
	}
	lt, ok := GetLeaveType(strings.TrimSpace(input.LeaveType))
	if !ok {
		return LeaveType{}, 0, &hr.ValidationError{Msg: fmt.Sprintf("invalid leave_type %q", input.LeaveType)}
	}
	if input.StartDate.IsZero() {
		return LeaveType{}, 0, &hr.ValidationError{Msg: "start_date is required"}
	}
	if input.EndDate.IsZero() {
		input.EndDate = input.StartDate
	}
	sd := time.Date(input.StartDate.Year(), input.StartDate.Month(), input.StartDate.Day(), 0, 0, 0, 0, time.UTC)
	ed := time.Date(input.EndDate.Year(), input.EndDate.Month(), input.EndDate.Day(), 0, 0, 0, 0, time.UTC)
	if ed.Before(sd) {
		return LeaveType{}, 0, &hr.ValidationError{Msg: "end_date cannot be before start_date"}
	}
	dayPart := strings.TrimSpace(input.DayPart)
	if dayPart == "" {
		dayPart = DayPartFull
	}
	if dayPart != DayPartFull && dayPart != DayPartFirstHalf && dayPart != DayPartSecondHalf {
		return LeaveType{}, 0, &hr.ValidationError{Msg: "day_part must be full, first_half, or second_half"}
	}
	if (dayPart == DayPartFirstHalf || dayPart == DayPartSecondHalf) && !lt.AllowHalfDay {
		return LeaveType{}, 0, &hr.ValidationError{Msg: fmt.Sprintf("%s leave does not allow half-day requests", lt.Name)}
	}
	days, err := ComputeWorkingDays(ctx, app, pool, input.AppliedByID, sd, ed, dayPart, lt.SandwichWeekendsHolidays)
	if err != nil {
		return LeaveType{}, 0, &hr.ValidationError{Msg: err.Error()}
	}
	if days <= 0 {
		return LeaveType{}, 0, &hr.ValidationError{Msg: "selected date range contains no countable leave days"}
	}
	if msg, err := validateLeaveEligibility(ctx, app, pool, input.AppliedByID, lt, days); err != nil {
		return LeaveType{}, 0, err
	} else if msg != "" {
		return LeaveType{}, 0, &hr.ValidationError{Msg: msg}
	}
	return lt, days, nil
}

func createLeaveApplication(ctx context.Context, app *core.App, pool *pgxpool.Pool, input LeaveApplicationWrite) (LeaveApplication, error) {
	if input.EndDate.IsZero() {
		input.EndDate = input.StartDate
	}
	if strings.TrimSpace(input.DayPart) == "" {
		input.DayPart = DayPartFull
	}
	lt, days, err := validateLeaveApplicationWrite(ctx, app, pool, input)
	if err != nil {
		return LeaveApplication{}, err
	}
	return scanLeaveApp(pool.QueryRow(ctx, `
		INSERT INTO hr_leaves.hr_leave_applications
		(created_at, updated_at, applied_by_id, leave_type, start_date, end_date, day_part, working_days, reason, status)
		VALUES (now(), now(), $1, $2, $3::date, $4::date, $5, $6, $7, 'pending')
		RETURNING `+leaveAppCols,
		input.AppliedByID, lt.Code,
		input.StartDate.Format("2006-01-02"), input.EndDate.Format("2006-01-02"),
		input.DayPart, days, strings.TrimSpace(input.Reason),
	))
}

func updateLeaveApplication(ctx context.Context, app *core.App, pool *pgxpool.Pool, id int64, input LeaveApplicationWrite) (LeaveApplication, error) {
	if id <= 0 {
		return LeaveApplication{}, &hr.ValidationError{Msg: "id must be a positive integer"}
	}
	cur, found, err := getLeaveApplication(ctx, pool, id)
	if err != nil {
		return LeaveApplication{}, err
	}
	if !found {
		return LeaveApplication{}, &hr.NotFoundError{What: fmt.Sprintf("leave_application #%d", id)}
	}
	if cur.Status != StatusPending {
		return LeaveApplication{}, &hr.ValidationError{Msg: "only pending leave applications can be edited"}
	}
	if input.AppliedByID <= 0 {
		input.AppliedByID = cur.AppliedByID
	}
	if input.EndDate.IsZero() {
		input.EndDate = input.StartDate
	}
	if strings.TrimSpace(input.DayPart) == "" {
		input.DayPart = DayPartFull
	}
	lt, days, err := validateLeaveApplicationWrite(ctx, app, pool, input)
	if err != nil {
		return LeaveApplication{}, err
	}
	return scanLeaveApp(pool.QueryRow(ctx, `
		UPDATE hr_leaves.hr_leave_applications SET
			applied_by_id = $2, leave_type = $3, start_date = $4::date, end_date = $5::date,
			day_part = $6, working_days = $7, reason = $8, updated_at = now()
		WHERE id = $1 AND status = 'pending'
		RETURNING `+leaveAppCols,
		id, input.AppliedByID, lt.Code,
		input.StartDate.Format("2006-01-02"), input.EndDate.Format("2006-01-02"),
		input.DayPart, days, strings.TrimSpace(input.Reason),
	))
}

func deleteLeaveApplication(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	var status string
	err := pool.QueryRow(ctx, `SELECT status FROM hr_leaves.hr_leave_applications WHERE id = $1`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return &hr.NotFoundError{What: fmt.Sprintf("leave_application #%d", id)}
	}
	if err != nil {
		return err
	}
	if status != StatusPending {
		return &hr.ValidationError{Msg: "only pending leave applications can be deleted; revoke the decision first"}
	}
	_, err = pool.Exec(ctx, `DELETE FROM hr_leaves.hr_leave_applications WHERE id = $1`, id)
	return err
}

// --- Leave Journal ---

const leaveJournalCols = `id, created_at, user_id, leave_type, application_id, datetime, amount::double precision, COALESCE(note,'')`

func getLeaveJournalEntry(ctx context.Context, pool *pgxpool.Pool, id int64) (LeaveJournalEntry, bool, error) {
	var j LeaveJournalEntry
	err := pool.QueryRow(ctx, `SELECT `+leaveJournalCols+` FROM hr_leaves.hr_leave_journal WHERE id = $1`, id).
		Scan(&j.ID, &j.CreatedAt, &j.UserID, &j.LeaveType, &j.ApplicationID, &j.Datetime, &j.Amount, &j.Note)
	if errors.Is(err, pgx.ErrNoRows) {
		return LeaveJournalEntry{}, false, nil
	}
	if err != nil {
		return LeaveJournalEntry{}, false, err
	}
	return j, true, nil
}

func searchLeaveJournal(ctx context.Context, pool *pgxpool.Pool, filter LeaveJournalFilter) ([]LeaveJournalEntry, error) {
	limit := clampLimit(filter.Limit)
	var conds []string
	var args []any
	if filter.UserID > 0 {
		args = append(args, filter.UserID)
		conds = append(conds, fmt.Sprintf("user_id = $%d", len(args)))
	}
	if lt := strings.TrimSpace(filter.LeaveType); lt != "" {
		args = append(args, lt)
		conds = append(conds, fmt.Sprintf("leave_type = $%d", len(args)))
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		args = append(args, pgdb.LikePattern(q))
		conds = append(conds, fmt.Sprintf("(LOWER(COALESCE(note,'')) LIKE $%d OR LOWER(leave_type) LIKE $%d)", len(args), len(args)))
	}
	sql := `SELECT ` + leaveJournalCols + ` FROM hr_leaves.hr_leave_journal`
	if len(conds) > 0 {
		sql += ` WHERE ` + strings.Join(conds, " AND ")
	}
	args = append(args, limit)
	sql += fmt.Sprintf(` ORDER BY datetime DESC, id DESC LIMIT $%d`, len(args))
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LeaveJournalEntry
	for rows.Next() {
		var j LeaveJournalEntry
		if err := rows.Scan(&j.ID, &j.CreatedAt, &j.UserID, &j.LeaveType, &j.ApplicationID, &j.Datetime, &j.Amount, &j.Note); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func updateLeaveJournalEntry(ctx context.Context, pool *pgxpool.Pool, id int64, input LeaveJournalUpdate) (LeaveJournalEntry, error) {
	if id <= 0 {
		return LeaveJournalEntry{}, &hr.ValidationError{Msg: "id must be a positive integer"}
	}
	lt, ok := GetLeaveType(strings.TrimSpace(input.LeaveType))
	if !ok {
		return LeaveJournalEntry{}, &hr.ValidationError{Msg: fmt.Sprintf("invalid leave_type %q", input.LeaveType)}
	}
	cur, found, err := getLeaveJournalEntry(ctx, pool, id)
	if err != nil {
		return LeaveJournalEntry{}, err
	}
	if !found {
		return LeaveJournalEntry{}, &hr.NotFoundError{What: fmt.Sprintf("leave_journal #%d", id)}
	}
	dt := cur.Datetime
	if input.Datetime != nil && !input.Datetime.IsZero() {
		dt = input.Datetime.UTC()
	}
	var j LeaveJournalEntry
	err = pool.QueryRow(ctx, `
		UPDATE hr_leaves.hr_leave_journal SET leave_type = $2, amount = $3, note = $4, datetime = $5
		WHERE id = $1
		RETURNING `+leaveJournalCols,
		id, lt.Code, input.Amount, strings.TrimSpace(input.Note), dt,
	).Scan(&j.ID, &j.CreatedAt, &j.UserID, &j.LeaveType, &j.ApplicationID, &j.Datetime, &j.Amount, &j.Note)
	return j, err
}

// --- Employee Leave Allocations ---

func getEmployeeLeaveAllocation(ctx context.Context, pool *pgxpool.Pool, userID int64, leaveType string) (EmployeeLeaveAllocation, bool, error) {
	var a EmployeeLeaveAllocation
	err := pool.QueryRow(ctx, `
		SELECT user_id, leave_type, enabled, accrual_amount::double precision,
		       schedule_kind, schedule_month, schedule_day, consecutive_required, max_balance::double precision
		FROM hr_leaves.hr_employee_leave_allocations
		WHERE user_id = $1 AND leave_type = $2`, userID, strings.TrimSpace(leaveType)).
		Scan(&a.UserID, &a.LeaveType, &a.Enabled, &a.AccrualAmount,
			&a.ScheduleKind, &a.ScheduleMonth, &a.ScheduleDay, &a.ConsecutiveRequired, &a.MaxBalance)
	if errors.Is(err, pgx.ErrNoRows) {
		return EmployeeLeaveAllocation{}, false, nil
	}
	if err != nil {
		return EmployeeLeaveAllocation{}, false, err
	}
	return a, true, nil
}

func searchEmployeeLeaveAllocations(ctx context.Context, pool *pgxpool.Pool, userID int64, leaveType string, limit int) ([]EmployeeLeaveAllocation, error) {
	limit = clampLimit(limit)
	var conds []string
	var args []any
	if userID > 0 {
		args = append(args, userID)
		conds = append(conds, fmt.Sprintf("user_id = $%d", len(args)))
	}
	if lt := strings.TrimSpace(leaveType); lt != "" {
		args = append(args, lt)
		conds = append(conds, fmt.Sprintf("leave_type = $%d", len(args)))
	}
	sql := `SELECT user_id, leave_type, enabled, accrual_amount::double precision,
		       schedule_kind, schedule_month, schedule_day, consecutive_required, max_balance::double precision
		FROM hr_leaves.hr_employee_leave_allocations`
	if len(conds) > 0 {
		sql += ` WHERE ` + strings.Join(conds, " AND ")
	}
	args = append(args, limit)
	sql += fmt.Sprintf(` ORDER BY user_id ASC, leave_type ASC LIMIT $%d`, len(args))
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EmployeeLeaveAllocation
	for rows.Next() {
		var a EmployeeLeaveAllocation
		if err := rows.Scan(&a.UserID, &a.LeaveType, &a.Enabled, &a.AccrualAmount,
			&a.ScheduleKind, &a.ScheduleMonth, &a.ScheduleDay, &a.ConsecutiveRequired, &a.MaxBalance); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func deleteEmployeeLeaveAllocation(ctx context.Context, pool *pgxpool.Pool, userID int64, leaveType string) error {
	tag, err := pool.Exec(ctx, `DELETE FROM hr_leaves.hr_employee_leave_allocations WHERE user_id = $1 AND leave_type = $2`, userID, strings.TrimSpace(leaveType))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &hr.NotFoundError{What: fmt.Sprintf("employee_leave_allocation (user #%d, %s)", userID, leaveType)}
	}
	return nil
}

func installCRUDServices(app *core.App) {
	set := func(name string, fn any) { app.SetItem(fn, routeOwner, "services", name) }
	// Applications
	set("get_leave_application", GetLeaveApplicationFunc(func(ctx context.Context, id int64) (LeaveApplication, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return LeaveApplication{}, false, err
		}
		return getLeaveApplication(ctx, pool, id)
	}))
	set("search_leave_applications", SearchLeaveApplicationsFunc(func(ctx context.Context, filter LeaveApplicationFilter) ([]LeaveApplication, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return searchLeaveApplications(ctx, pool, filter)
	}))
	set("create_leave_application", CreateLeaveApplicationFunc(func(ctx context.Context, input LeaveApplicationWrite) (LeaveApplication, error) {
		pool, err := poolOf(app)
		if err != nil {
			return LeaveApplication{}, err
		}
		return createLeaveApplication(ctx, app, pool, input)
	}))
	set("update_leave_application", UpdateLeaveApplicationFunc(func(ctx context.Context, id int64, input LeaveApplicationWrite) (LeaveApplication, error) {
		pool, err := poolOf(app)
		if err != nil {
			return LeaveApplication{}, err
		}
		return updateLeaveApplication(ctx, app, pool, id, input)
	}))
	set("delete_leave_application", DeleteLeaveApplicationFunc(func(ctx context.Context, id int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return deleteLeaveApplication(ctx, pool, id)
	}))
	set("approve_leave", ApproveLeaveFunc(func(ctx context.Context, id, approverID int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return approveLeave(ctx, pool, id, approverID)
	}))
	set("reject_leave", RejectLeaveFunc(func(ctx context.Context, id, rejectedByID int64, reason *string) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return rejectLeave(ctx, pool, id, rejectedByID, reason)
	}))
	set("revoke_leave_decision", RevokeLeaveDecisionFunc(func(ctx context.Context, id int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return revokeLeaveDecision(ctx, pool, id)
	}))
	set("eligible_leave_types", EligibleLeaveTypesFunc(func(ctx context.Context, userID int64, startDate, endDate, dayPart string) ([]EligibleLeaveTypeInfo, float64, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, 0, err
		}
		types, bals, reqDays, err := computeEligibleLeaveTypes(ctx, app, pool, userID, startDate, endDate, dayPart)
		if err != nil {
			return nil, 0, err
		}
		out := make([]EligibleLeaveTypeInfo, 0, len(types))
		for _, lt := range types {
			out = append(out, EligibleLeaveTypeInfo{
				Code:                 lt.Code,
				Name:                 lt.Name,
				IsPaid:               lt.IsPaid,
				AllowNegativeBalance: lt.AllowNegativeBalance,
				Balance:              bals[lt.Code],
			})
		}
		return out, reqDays, nil
	}))
	// Journal
	set("get_leave_journal_entry", GetLeaveJournalEntryFunc(func(ctx context.Context, id int64) (LeaveJournalEntry, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return LeaveJournalEntry{}, false, err
		}
		return getLeaveJournalEntry(ctx, pool, id)
	}))
	set("search_leave_journal", SearchLeaveJournalFunc(func(ctx context.Context, filter LeaveJournalFilter) ([]LeaveJournalEntry, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return searchLeaveJournal(ctx, pool, filter)
	}))
	set("update_leave_journal_entry", UpdateLeaveJournalEntryFunc(func(ctx context.Context, id int64, input LeaveJournalUpdate) (LeaveJournalEntry, error) {
		pool, err := poolOf(app)
		if err != nil {
			return LeaveJournalEntry{}, err
		}
		return updateLeaveJournalEntry(ctx, pool, id, input)
	}))
	set("recalculate_leave_journal", RecalculateLeaveJournalFunc(func(ctx context.Context, targetUserID *int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return RecalculateLeaveJournal(ctx, app, pool, targetUserID, time.Now().UTC())
	}))
	// Employee leave allocations
	set("get_employee_leave_allocation", GetEmployeeLeaveAllocationFunc(func(ctx context.Context, userID int64, leaveType string) (EmployeeLeaveAllocation, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return EmployeeLeaveAllocation{}, false, err
		}
		return getEmployeeLeaveAllocation(ctx, pool, userID, leaveType)
	}))
	set("search_employee_leave_allocations", SearchEmployeeLeaveAllocationsFunc(func(ctx context.Context, userID int64, leaveType string, limit int) ([]EmployeeLeaveAllocation, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return searchEmployeeLeaveAllocations(ctx, pool, userID, leaveType, limit)
	}))
	set("save_employee_leave_allocation", SaveEmployeeLeaveAllocationFunc(func(ctx context.Context, a EmployeeLeaveAllocation) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return SaveEmployeeLeaveAllocation(ctx, pool, a)
	}))
	set("delete_employee_leave_allocation", DeleteEmployeeLeaveAllocationFunc(func(ctx context.Context, userID int64, leaveType string) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return deleteEmployeeLeaveAllocation(ctx, pool, userID, leaveType)
	}))
}
