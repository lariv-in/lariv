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
)

const overtimeEntryCols = `id, created_at, updated_at, user_id, work_date, day_type,
	worked_duration, expected_duration, overtime_duration, undertime_duration,
	multiplier::double precision, weighted_overtime, proposed_co::double precision, approved_co::double precision,
	status, decided_by_id, decided_at, COALESCE(decision_note,''), journal_entry_id`

func scanOvertimeEntry(row pgx.Row) (OvertimeEntry, error) {
	var e OvertimeEntry
	var w, exp, ot, ut, wt int64
	err := row.Scan(
		&e.ID, &e.CreatedAt, &e.UpdatedAt, &e.UserID, &e.WorkDate, &e.DayType,
		&w, &exp, &ot, &ut,
		&e.Multiplier, &wt, &e.ProposedCO, &e.ApprovedCO,
		&e.Status, &e.DecidedByID, &e.DecidedAt, &e.DecisionNote, &e.JournalEntryID,
	)
	if err != nil {
		return OvertimeEntry{}, err
	}
	e.WorkedDuration = time.Duration(w)
	e.ExpectedDuration = time.Duration(exp)
	e.OvertimeDuration = time.Duration(ot)
	e.UndertimeDuration = time.Duration(ut)
	e.WeightedOvertime = time.Duration(wt)
	return e, nil
}

func validateOvertimeEntryWrite(input OvertimeEntryWrite) (OvertimeEntryWrite, time.Duration, error) {
	if input.UserID <= 0 {
		return OvertimeEntryWrite{}, 0, &hr.ValidationError{Msg: "user_id must be a positive integer"}
	}
	if input.WorkDate.IsZero() {
		return OvertimeEntryWrite{}, 0, &hr.ValidationError{Msg: "work_date is required"}
	}
	input.DayType = strings.TrimSpace(input.DayType)
	if input.DayType == "" {
		input.DayType = "working"
	}
	switch input.DayType {
	case "working", "weekend", "holiday", "off_day":
	default:
		return OvertimeEntryWrite{}, 0, &hr.ValidationError{Msg: "day_type must be working, weekend, holiday, or off_day"}
	}
	if input.WorkedDuration < 0 || input.ExpectedDuration < 0 || input.OvertimeDuration < 0 || input.UndertimeDuration < 0 {
		return OvertimeEntryWrite{}, 0, &hr.ValidationError{Msg: "durations cannot be negative"}
	}
	if input.Multiplier <= 0 {
		input.Multiplier = 1.0
	}
	if input.ProposedCO < 0 {
		return OvertimeEntryWrite{}, 0, &hr.ValidationError{Msg: "proposed_co cannot be negative"}
	}
	weighted := time.Duration(float64(input.OvertimeDuration) * input.Multiplier)
	return input, weighted, nil
}

func getOvertimeEntry(ctx context.Context, pool *pgxpool.Pool, id int64) (OvertimeEntry, bool, error) {
	e, err := scanOvertimeEntry(pool.QueryRow(ctx, `SELECT `+overtimeEntryCols+` FROM hr_overtime.hr_overtime_entries WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return OvertimeEntry{}, false, nil
	}
	if err != nil {
		return OvertimeEntry{}, false, err
	}
	return e, true, nil
}

func searchOvertimeEntries(ctx context.Context, pool *pgxpool.Pool, filter OvertimeEntryFilter) ([]OvertimeEntry, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	var conds []string
	var args []any
	if filter.UserID > 0 {
		args = append(args, filter.UserID)
		conds = append(conds, fmt.Sprintf("user_id = $%d", len(args)))
	}
	if st := strings.TrimSpace(filter.Status); st != "" {
		args = append(args, st)
		conds = append(conds, fmt.Sprintf("status = $%d", len(args)))
	}
	if filter.From != nil && !filter.From.IsZero() {
		args = append(args, filter.From.Format("2006-01-02"))
		conds = append(conds, fmt.Sprintf("work_date >= $%d::date", len(args)))
	}
	if filter.To != nil && !filter.To.IsZero() {
		args = append(args, filter.To.Format("2006-01-02"))
		conds = append(conds, fmt.Sprintf("work_date <= $%d::date", len(args)))
	}
	sql := `SELECT ` + overtimeEntryCols + ` FROM hr_overtime.hr_overtime_entries`
	if len(conds) > 0 {
		sql += ` WHERE ` + strings.Join(conds, " AND ")
	}
	args = append(args, limit)
	sql += fmt.Sprintf(` ORDER BY work_date DESC, id DESC LIMIT $%d`, len(args))
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OvertimeEntry
	for rows.Next() {
		e, err := scanOvertimeEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func createOvertimeEntry(ctx context.Context, pool *pgxpool.Pool, input OvertimeEntryWrite) (OvertimeEntry, error) {
	input, weighted, err := validateOvertimeEntryWrite(input)
	if err != nil {
		return OvertimeEntry{}, err
	}
	return scanOvertimeEntry(pool.QueryRow(ctx, `
		INSERT INTO hr_overtime.hr_overtime_entries
		(created_at, updated_at, user_id, work_date, day_type, worked_duration, expected_duration,
		 overtime_duration, undertime_duration, multiplier, weighted_overtime, proposed_co, approved_co, status, decision_note)
		VALUES (now(), now(), $1, $2::date, $3, $4, $5, $6, $7, $8, $9, $10, $10, 'pending', $11)
		RETURNING `+overtimeEntryCols,
		input.UserID, input.WorkDate.Format("2006-01-02"), input.DayType,
		int64(input.WorkedDuration), int64(input.ExpectedDuration),
		int64(input.OvertimeDuration), int64(input.UndertimeDuration),
		input.Multiplier, int64(weighted), input.ProposedCO, strings.TrimSpace(input.DecisionNote),
	))
}

func updateOvertimeEntry(ctx context.Context, pool *pgxpool.Pool, id int64, input OvertimeEntryWrite) (OvertimeEntry, error) {
	if id <= 0 {
		return OvertimeEntry{}, &hr.ValidationError{Msg: "id must be a positive integer"}
	}
	input, weighted, err := validateOvertimeEntryWrite(input)
	if err != nil {
		return OvertimeEntry{}, err
	}
	cur, found, err := getOvertimeEntry(ctx, pool, id)
	if err != nil {
		return OvertimeEntry{}, err
	}
	if !found {
		return OvertimeEntry{}, &hr.NotFoundError{What: fmt.Sprintf("overtime_entry #%d", id)}
	}
	if cur.Status != "pending" {
		return OvertimeEntry{}, &hr.ValidationError{Msg: "only pending overtime entries can be edited; revoke the decision first"}
	}
	return scanOvertimeEntry(pool.QueryRow(ctx, `
		UPDATE hr_overtime.hr_overtime_entries SET
			user_id = $2, work_date = $3::date, day_type = $4,
			worked_duration = $5, expected_duration = $6, overtime_duration = $7, undertime_duration = $8,
			multiplier = $9, weighted_overtime = $10, proposed_co = $11, approved_co = $11,
			decision_note = $12, updated_at = now()
		WHERE id = $1 AND status = 'pending'
		RETURNING `+overtimeEntryCols,
		id, input.UserID, input.WorkDate.Format("2006-01-02"), input.DayType,
		int64(input.WorkedDuration), int64(input.ExpectedDuration),
		int64(input.OvertimeDuration), int64(input.UndertimeDuration),
		input.Multiplier, int64(weighted), input.ProposedCO, strings.TrimSpace(input.DecisionNote),
	))
}

func deleteOvertimeEntry(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	var status string
	err := pool.QueryRow(ctx, `SELECT status FROM hr_overtime.hr_overtime_entries WHERE id = $1`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return &hr.NotFoundError{What: fmt.Sprintf("overtime_entry #%d", id)}
	}
	if err != nil {
		return err
	}
	if status == "approved" {
		return &hr.ValidationError{Msg: "approved overtime entries cannot be deleted; revoke the decision first"}
	}
	_, err = pool.Exec(ctx, `DELETE FROM hr_overtime.hr_overtime_entries WHERE id = $1`, id)
	return err
}

func updateOvertimePreferences(ctx context.Context, pool *pgxpool.Pool, patch OvertimePreferencesUpdate) (OvertimePreferences, error) {
	cur, err := loadOvertimePreferences(ctx, pool)
	if err != nil {
		return OvertimePreferences{}, err
	}
	if patch.SetMinimumOvertime {
		if patch.MinimumOvertime != nil && *patch.MinimumOvertime <= 0 {
			return OvertimePreferences{}, &hr.ValidationError{Msg: "minimum_overtime must be greater than zero"}
		}
		cur.MinimumOvertime = patch.MinimumOvertime
	}
	if patch.SetOvertimeDebounce {
		if patch.OvertimeDebounce != nil && *patch.OvertimeDebounce < 0 {
			return OvertimePreferences{}, &hr.ValidationError{Msg: "overtime_debounce cannot be negative"}
		}
		cur.OvertimeDebounce = patch.OvertimeDebounce
	}
	if patch.SetCOHoursPerDay {
		if patch.COHoursPerDay != nil && *patch.COHoursPerDay <= 0 {
			return OvertimePreferences{}, &hr.ValidationError{Msg: "co_hours_per_day must be greater than zero"}
		}
		cur.COHoursPerDay = patch.COHoursPerDay
	}
	if patch.SetAllowHalfCO {
		cur.AllowHalfCO = patch.AllowHalfCO
	}
	if patch.SetHourlyRateExpression {
		expr := strings.TrimSpace(patch.HourlyRateExpression)
		if err := ValidateHourlyRateExprSyntax(expr); err != nil {
			return OvertimePreferences{}, err
		}
		cur.HourlyRateExpression = expr
	}
	var minNanos, debNanos, coNanos *int64
	if cur.MinimumOvertime != nil {
		v := int64(*cur.MinimumOvertime)
		minNanos = &v
	}
	if cur.OvertimeDebounce != nil {
		v := int64(*cur.OvertimeDebounce)
		debNanos = &v
	}
	if cur.COHoursPerDay != nil {
		v := int64(*cur.COHoursPerDay)
		coNanos = &v
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return OvertimePreferences{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO hr_overtime.hr_overtime_preferences (id, created_at) VALUES (1, now()) ON CONFLICT (id) DO NOTHING`); err != nil {
		return OvertimePreferences{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE hr_overtime.hr_overtime_preferences SET minimum_overtime = $1, overtime_debounce = $2, co_hours_per_day = $3, allow_half_co = $4, hourly_rate_expression = $5, updated_at = now() WHERE id = 1`,
		minNanos, debNanos, coNanos, cur.AllowHalfCO, cur.HourlyRateExpression); err != nil {
		return OvertimePreferences{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return OvertimePreferences{}, err
	}
	return cur, nil
}

func installServices(app *core.App) {
	set := func(name string, fn any) { app.SetItem(fn, routeOwner, "services", name) }
	set("get_overtime_entry", GetOvertimeEntryFunc(func(ctx context.Context, id int64) (OvertimeEntry, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return OvertimeEntry{}, false, err
		}
		return getOvertimeEntry(ctx, pool, id)
	}))
	set("search_overtime_entries", SearchOvertimeEntriesFunc(func(ctx context.Context, filter OvertimeEntryFilter) ([]OvertimeEntry, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return searchOvertimeEntries(ctx, pool, filter)
	}))
	set("create_overtime_entry", CreateOvertimeEntryFunc(func(ctx context.Context, input OvertimeEntryWrite) (OvertimeEntry, error) {
		pool, err := poolOf(app)
		if err != nil {
			return OvertimeEntry{}, err
		}
		return createOvertimeEntry(ctx, pool, input)
	}))
	set("update_overtime_entry", UpdateOvertimeEntryFunc(func(ctx context.Context, id int64, input OvertimeEntryWrite) (OvertimeEntry, error) {
		pool, err := poolOf(app)
		if err != nil {
			return OvertimeEntry{}, err
		}
		return updateOvertimeEntry(ctx, pool, id, input)
	}))
	set("delete_overtime_entry", DeleteOvertimeEntryFunc(func(ctx context.Context, id int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return deleteOvertimeEntry(ctx, pool, id)
	}))
	set("scan_overtime_entries", ScanOvertimeEntriesFunc(func(ctx context.Context) (int, error) {
		pool, err := poolOf(app)
		if err != nil {
			return 0, err
		}
		return DetectPendingOvertime(ctx, app, pool)
	}))
	set("approve_overtime_entry", ApproveOvertimeEntryFunc(func(ctx context.Context, id, approverID int64, coOverride *float64, note string) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return ApproveOvertimeEntry(ctx, app, pool, id, approverID, coOverride, note)
	}))
	set("reject_overtime_entry", RejectOvertimeEntryFunc(func(ctx context.Context, id, rejectorID int64, note string) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return RejectOvertimeEntry(ctx, pool, id, rejectorID, note)
	}))
	set("revoke_overtime_entry", RevokeOvertimeEntryFunc(func(ctx context.Context, id int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return RevokeOvertimeEntry(ctx, app, pool, id)
	}))
	set("overtime_payout_summaries", OvertimePayoutSummariesFunc(func(ctx context.Context, filterUserID int64) ([]EmployeePayoutSummary, float64, float64, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, 0, 0, err
		}
		return LoadOvertimePayoutSummaries(ctx, app, pool, filterUserID)
	}))
	set("get_overtime_preferences", GetOvertimePreferencesFunc(func(ctx context.Context) (OvertimePreferences, error) {
		pool, err := poolOf(app)
		if err != nil {
			return OvertimePreferences{}, err
		}
		return loadOvertimePreferences(ctx, pool)
	}))
	set("update_overtime_preferences", UpdateOvertimePreferencesFunc(func(ctx context.Context, patch OvertimePreferencesUpdate) (OvertimePreferences, error) {
		pool, err := poolOf(app)
		if err != nil {
			return OvertimePreferences{}, err
		}
		return updateOvertimePreferences(ctx, pool, patch)
	}))
}
