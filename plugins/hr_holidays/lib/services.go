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

func validateWorkScheduleWrite(input WorkScheduleWrite) (WorkScheduleWrite, error) {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		return WorkScheduleWrite{}, &hr.ValidationError{Msg: "name is required"}
	}
	input.Timezone = strings.TrimSpace(input.Timezone)
	if input.Timezone == "" {
		input.Timezone = hr.DefaultLeaveTimezone
	}
	if !hr.TimezoneIsValid(input.Timezone) {
		return WorkScheduleWrite{}, &hr.ValidationError{Msg: "timezone must be a valid IANA timezone"}
	}
	if input.WeeklyOffDays == nil {
		input.WeeklyOffDays = []int16{}
	}
	seen := make(map[int16]bool, len(input.WeeklyOffDays))
	dedup := make([]int16, 0, len(input.WeeklyOffDays))
	for _, d := range input.WeeklyOffDays {
		if d < 0 || d > 6 {
			return WorkScheduleWrite{}, &hr.ValidationError{Msg: "weekly_off_days entries must be 0 (Sunday) through 6 (Saturday)"}
		}
		if !seen[d] {
			seen[d] = true
			dedup = append(dedup, d)
		}
	}
	input.WeeklyOffDays = dedup
	if input.ExpectedHours != nil && *input.ExpectedHours <= 0 {
		return WorkScheduleWrite{}, &hr.ValidationError{Msg: "expected_hours must be greater than zero"}
	}
	if input.AutoTimeout != nil && *input.AutoTimeout <= 0 {
		return WorkScheduleWrite{}, &hr.ValidationError{Msg: "auto_timeout must be greater than zero"}
	}
	if input.WeekendOTMultiplier <= 0 {
		input.WeekendOTMultiplier = 1.0
	}
	if input.HolidayOTMultiplier <= 0 {
		input.HolidayOTMultiplier = 1.0
	}
	return input, nil
}

func searchWorkSchedules(ctx context.Context, pool *pgxpool.Pool, filter WorkScheduleFilter) ([]WorkSchedule, error) {
	limit := clampLimit(filter.Limit)
	q := strings.TrimSpace(filter.Query)
	var rows pgx.Rows
	var err error
	if q == "" {
		rows, err = pool.Query(ctx, `SELECT `+workScheduleCols+` FROM hr_holidays.hr_work_schedules ORDER BY is_default DESC, id ASC LIMIT $1`, limit)
	} else {
		rows, err = pool.Query(ctx, `SELECT `+workScheduleCols+` FROM hr_holidays.hr_work_schedules WHERE LOWER(name) LIKE $1 OR LOWER(timezone) LIKE $1 ORDER BY is_default DESC, id ASC LIMIT $2`, pgdb.LikePattern(q), limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WorkSchedule
	for rows.Next() {
		s, err := scanWorkSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func timePtrClock(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("15:04:05")
}

func durationPtrNanos(d *time.Duration) any {
	if d == nil {
		return nil
	}
	return int64(*d)
}

func createWorkSchedule(ctx context.Context, pool *pgxpool.Pool, input WorkScheduleWrite) (WorkSchedule, error) {
	input, err := validateWorkScheduleWrite(input)
	if err != nil {
		return WorkSchedule{}, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return WorkSchedule{}, err
	}
	defer tx.Rollback(ctx)
	if input.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE hr_holidays.hr_work_schedules SET is_default = false, updated_at = now() WHERE is_default = true`); err != nil {
			return WorkSchedule{}, err
		}
	}
	s, err := scanWorkSchedule(tx.QueryRow(ctx, `
		INSERT INTO hr_holidays.hr_work_schedules
		(created_at, updated_at, name, is_default, timezone, weekly_off_days, work_start, work_end, expected_hours, auto_timeout, weekend_ot_multiplier, holiday_ot_multiplier)
		VALUES (now(), now(), $1, $2, $3, $4, $5::time, $6::time, $7, $8, $9, $10)
		RETURNING `+workScheduleCols,
		input.Name, input.IsDefault, input.Timezone, input.WeeklyOffDays,
		timePtrClock(input.WorkStart), timePtrClock(input.WorkEnd),
		durationPtrNanos(input.ExpectedHours), durationPtrNanos(input.AutoTimeout),
		input.WeekendOTMultiplier, input.HolidayOTMultiplier,
	))
	if err != nil {
		return WorkSchedule{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return WorkSchedule{}, err
	}
	return s, nil
}

func updateWorkSchedule(ctx context.Context, pool *pgxpool.Pool, id int64, input WorkScheduleWrite) (WorkSchedule, error) {
	if id <= 0 {
		return WorkSchedule{}, &hr.ValidationError{Msg: "id must be a positive integer"}
	}
	input, err := validateWorkScheduleWrite(input)
	if err != nil {
		return WorkSchedule{}, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return WorkSchedule{}, err
	}
	defer tx.Rollback(ctx)
	if input.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE hr_holidays.hr_work_schedules SET is_default = false, updated_at = now() WHERE is_default = true AND id <> $1`, id); err != nil {
			return WorkSchedule{}, err
		}
	}
	s, err := scanWorkSchedule(tx.QueryRow(ctx, `
		UPDATE hr_holidays.hr_work_schedules SET
			name = $2, is_default = $3, timezone = $4, weekly_off_days = $5,
			work_start = $6::time, work_end = $7::time, expected_hours = $8, auto_timeout = $9,
			weekend_ot_multiplier = $10, holiday_ot_multiplier = $11, updated_at = now()
		WHERE id = $1
		RETURNING `+workScheduleCols,
		id, input.Name, input.IsDefault, input.Timezone, input.WeeklyOffDays,
		timePtrClock(input.WorkStart), timePtrClock(input.WorkEnd),
		durationPtrNanos(input.ExpectedHours), durationPtrNanos(input.AutoTimeout),
		input.WeekendOTMultiplier, input.HolidayOTMultiplier,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return WorkSchedule{}, &hr.NotFoundError{What: fmt.Sprintf("work_schedule #%d", id)}
	}
	if err != nil {
		return WorkSchedule{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return WorkSchedule{}, err
	}
	return s, nil
}

func deleteWorkSchedule(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, _ = tx.Exec(ctx, `UPDATE hr.hr_preferences SET default_schedule_id = NULL, updated_at = now() WHERE id = 1 AND default_schedule_id = $1`, id)
	_, _ = tx.Exec(ctx, `UPDATE hr.hr_employees SET schedule_id = NULL, updated_at = now() WHERE schedule_id = $1`, id)
	tag, err := tx.Exec(ctx, `DELETE FROM hr_holidays.hr_work_schedules WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &hr.NotFoundError{What: fmt.Sprintf("work_schedule #%d", id)}
	}
	return tx.Commit(ctx)
}

// --- Holidays ---

func validateHolidayWrite(input HolidayWrite) (HolidayWrite, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	if input.Title == "" {
		return HolidayWrite{}, &hr.ValidationError{Msg: "title is required"}
	}
	if input.Date.IsZero() {
		return HolidayWrite{}, &hr.ValidationError{Msg: "date is required"}
	}
	input.Kind = strings.TrimSpace(input.Kind)
	if input.Kind == "" {
		input.Kind = HolidayPublic
	}
	if input.Kind != HolidayPublic && input.Kind != HolidayOptional && input.Kind != HolidayWorkingOverride {
		return HolidayWrite{}, &hr.ValidationError{Msg: "kind must be public_holiday, optional_holiday, or working_override"}
	}
	return input, nil
}

const holidayCols = `id, created_at, updated_at, title, COALESCE(description,''), date, kind`

func getHoliday(ctx context.Context, pool *pgxpool.Pool, id int64) (Holiday, bool, error) {
	var h Holiday
	err := pool.QueryRow(ctx, `SELECT `+holidayCols+` FROM hr_holidays.hr_holidays WHERE id = $1`, id).
		Scan(&h.ID, &h.CreatedAt, &h.UpdatedAt, &h.Title, &h.Description, &h.Date, &h.Kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return Holiday{}, false, nil
	}
	if err != nil {
		return Holiday{}, false, err
	}
	return h, true, nil
}

func searchHolidays(ctx context.Context, pool *pgxpool.Pool, filter HolidayFilter) ([]Holiday, error) {
	limit := clampLimit(filter.Limit)
	var conds []string
	var args []any
	if q := strings.TrimSpace(filter.Query); q != "" {
		args = append(args, pgdb.LikePattern(q))
		conds = append(conds, fmt.Sprintf("(LOWER(title) LIKE $%d OR LOWER(COALESCE(description,'')) LIKE $%d)", len(args), len(args)))
	}
	if k := strings.TrimSpace(filter.Kind); k != "" {
		args = append(args, k)
		conds = append(conds, fmt.Sprintf("kind = $%d", len(args)))
	}
	if filter.From != nil && !filter.From.IsZero() {
		args = append(args, filter.From.Format("2006-01-02"))
		conds = append(conds, fmt.Sprintf("date >= $%d::date", len(args)))
	}
	if filter.To != nil && !filter.To.IsZero() {
		args = append(args, filter.To.Format("2006-01-02"))
		conds = append(conds, fmt.Sprintf("date <= $%d::date", len(args)))
	}
	sql := `SELECT ` + holidayCols + ` FROM hr_holidays.hr_holidays`
	if len(conds) > 0 {
		sql += ` WHERE ` + strings.Join(conds, " AND ")
	}
	args = append(args, limit)
	sql += fmt.Sprintf(` ORDER BY date ASC, id ASC LIMIT $%d`, len(args))
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Holiday
	for rows.Next() {
		var h Holiday
		if err := rows.Scan(&h.ID, &h.CreatedAt, &h.UpdatedAt, &h.Title, &h.Description, &h.Date, &h.Kind); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func createHoliday(ctx context.Context, pool *pgxpool.Pool, input HolidayWrite) (Holiday, error) {
	input, err := validateHolidayWrite(input)
	if err != nil {
		return Holiday{}, err
	}
	var h Holiday
	err = pool.QueryRow(ctx, `
		INSERT INTO hr_holidays.hr_holidays (created_at, updated_at, title, description, date, kind)
		VALUES (now(), now(), $1, $2, $3::date, $4)
		RETURNING `+holidayCols,
		input.Title, input.Description, input.Date.Format("2006-01-02"), input.Kind,
	).Scan(&h.ID, &h.CreatedAt, &h.UpdatedAt, &h.Title, &h.Description, &h.Date, &h.Kind)
	return h, err
}

func updateHoliday(ctx context.Context, pool *pgxpool.Pool, id int64, input HolidayWrite) (Holiday, error) {
	if id <= 0 {
		return Holiday{}, &hr.ValidationError{Msg: "id must be a positive integer"}
	}
	input, err := validateHolidayWrite(input)
	if err != nil {
		return Holiday{}, err
	}
	var h Holiday
	err = pool.QueryRow(ctx, `
		UPDATE hr_holidays.hr_holidays SET title = $2, description = $3, date = $4::date, kind = $5, updated_at = now()
		WHERE id = $1
		RETURNING `+holidayCols,
		id, input.Title, input.Description, input.Date.Format("2006-01-02"), input.Kind,
	).Scan(&h.ID, &h.CreatedAt, &h.UpdatedAt, &h.Title, &h.Description, &h.Date, &h.Kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return Holiday{}, &hr.NotFoundError{What: fmt.Sprintf("holiday #%d", id)}
	}
	return h, err
}

func deleteHoliday(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM hr_holidays.hr_holidays WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &hr.NotFoundError{What: fmt.Sprintf("holiday #%d", id)}
	}
	return nil
}

// --- Off Blocks ---

func validateOffBlockWrite(input OffBlockWrite) (OffBlockWrite, error) {
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" {
		return OffBlockWrite{}, &hr.ValidationError{Msg: "title is required"}
	}
	input.Kind = strings.TrimSpace(input.Kind)
	if input.Kind == "" {
		input.Kind = OffBlockUnscheduled
	}
	if input.Kind != OffBlockUnscheduled && input.Kind != OffBlockPaidOff {
		return OffBlockWrite{}, &hr.ValidationError{Msg: "kind must be unscheduled_day_off or paid_off"}
	}
	if input.StartTime.IsZero() || input.EndTime.IsZero() {
		return OffBlockWrite{}, &hr.ValidationError{Msg: "start_time and end_time are required"}
	}
	if !input.EndTime.After(input.StartTime) {
		return OffBlockWrite{}, &hr.ValidationError{Msg: "end_time must be after start_time"}
	}
	if input.UserID != nil && *input.UserID <= 0 {
		input.UserID = nil
	}
	return input, nil
}

const offBlockCols = `id, created_at, updated_at, user_id, title, kind, start_time, end_time`

func getOffBlock(ctx context.Context, pool *pgxpool.Pool, id int64) (OffBlockRecord, bool, error) {
	var b OffBlockRecord
	err := pool.QueryRow(ctx, `SELECT `+offBlockCols+` FROM hr_holidays.hr_off_blocks WHERE id = $1`, id).
		Scan(&b.ID, &b.CreatedAt, &b.UpdatedAt, &b.UserID, &b.Title, &b.Kind, &b.StartTime, &b.EndTime)
	if errors.Is(err, pgx.ErrNoRows) {
		return OffBlockRecord{}, false, nil
	}
	if err != nil {
		return OffBlockRecord{}, false, err
	}
	return b, true, nil
}

func searchOffBlocks(ctx context.Context, pool *pgxpool.Pool, filter OffBlockFilter) ([]OffBlockRecord, error) {
	limit := clampLimit(filter.Limit)
	var conds []string
	var args []any
	if q := strings.TrimSpace(filter.Query); q != "" {
		args = append(args, pgdb.LikePattern(q))
		conds = append(conds, fmt.Sprintf("LOWER(title) LIKE $%d", len(args)))
	}
	if filter.UserID != nil {
		args = append(args, *filter.UserID)
		conds = append(conds, fmt.Sprintf("user_id = $%d", len(args)))
	}
	if k := strings.TrimSpace(filter.Kind); k != "" {
		args = append(args, k)
		conds = append(conds, fmt.Sprintf("kind = $%d", len(args)))
	}
	if filter.From != nil && !filter.From.IsZero() {
		args = append(args, filter.From.UTC())
		conds = append(conds, fmt.Sprintf("end_time > $%d", len(args)))
	}
	if filter.To != nil && !filter.To.IsZero() {
		args = append(args, filter.To.UTC())
		conds = append(conds, fmt.Sprintf("start_time < $%d", len(args)))
	}
	sql := `SELECT ` + offBlockCols + ` FROM hr_holidays.hr_off_blocks`
	if len(conds) > 0 {
		sql += ` WHERE ` + strings.Join(conds, " AND ")
	}
	args = append(args, limit)
	sql += fmt.Sprintf(` ORDER BY start_time DESC, id DESC LIMIT $%d`, len(args))
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OffBlockRecord
	for rows.Next() {
		var b OffBlockRecord
		if err := rows.Scan(&b.ID, &b.CreatedAt, &b.UpdatedAt, &b.UserID, &b.Title, &b.Kind, &b.StartTime, &b.EndTime); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func createOffBlock(ctx context.Context, pool *pgxpool.Pool, input OffBlockWrite) (OffBlockRecord, error) {
	input, err := validateOffBlockWrite(input)
	if err != nil {
		return OffBlockRecord{}, err
	}
	var b OffBlockRecord
	err = pool.QueryRow(ctx, `
		INSERT INTO hr_holidays.hr_off_blocks (created_at, updated_at, user_id, title, kind, start_time, end_time)
		VALUES (now(), now(), $1, $2, $3, $4, $5)
		RETURNING `+offBlockCols,
		input.UserID, input.Title, input.Kind, input.StartTime.UTC(), input.EndTime.UTC(),
	).Scan(&b.ID, &b.CreatedAt, &b.UpdatedAt, &b.UserID, &b.Title, &b.Kind, &b.StartTime, &b.EndTime)
	return b, err
}

func updateOffBlock(ctx context.Context, pool *pgxpool.Pool, id int64, input OffBlockWrite) (OffBlockRecord, error) {
	if id <= 0 {
		return OffBlockRecord{}, &hr.ValidationError{Msg: "id must be a positive integer"}
	}
	input, err := validateOffBlockWrite(input)
	if err != nil {
		return OffBlockRecord{}, err
	}
	var b OffBlockRecord
	err = pool.QueryRow(ctx, `
		UPDATE hr_holidays.hr_off_blocks SET user_id = $2, title = $3, kind = $4, start_time = $5, end_time = $6, updated_at = now()
		WHERE id = $1
		RETURNING `+offBlockCols,
		id, input.UserID, input.Title, input.Kind, input.StartTime.UTC(), input.EndTime.UTC(),
	).Scan(&b.ID, &b.CreatedAt, &b.UpdatedAt, &b.UserID, &b.Title, &b.Kind, &b.StartTime, &b.EndTime)
	if errors.Is(err, pgx.ErrNoRows) {
		return OffBlockRecord{}, &hr.NotFoundError{What: fmt.Sprintf("off_block #%d", id)}
	}
	return b, err
}

func deleteOffBlock(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM hr_holidays.hr_off_blocks WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return &hr.NotFoundError{What: fmt.Sprintf("off_block #%d", id)}
	}
	return nil
}

func installCRUDServices(app *core.App) {
	set := func(name string, fn any) { app.SetItem(fn, routeOwner, "services", name) }
	// Work schedules
	set("get_work_schedule", GetWorkScheduleFunc(func(ctx context.Context, id int64) (WorkSchedule, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return WorkSchedule{}, false, err
		}
		return getWorkSchedule(ctx, pool, id)
	}))
	set("search_work_schedules", SearchWorkSchedulesFunc(func(ctx context.Context, filter WorkScheduleFilter) ([]WorkSchedule, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return searchWorkSchedules(ctx, pool, filter)
	}))
	set("create_work_schedule", CreateWorkScheduleFunc(func(ctx context.Context, input WorkScheduleWrite) (WorkSchedule, error) {
		pool, err := poolOf(app)
		if err != nil {
			return WorkSchedule{}, err
		}
		return createWorkSchedule(ctx, pool, input)
	}))
	set("update_work_schedule", UpdateWorkScheduleFunc(func(ctx context.Context, id int64, input WorkScheduleWrite) (WorkSchedule, error) {
		pool, err := poolOf(app)
		if err != nil {
			return WorkSchedule{}, err
		}
		return updateWorkSchedule(ctx, pool, id, input)
	}))
	set("delete_work_schedule", DeleteWorkScheduleFunc(func(ctx context.Context, id int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return deleteWorkSchedule(ctx, pool, id)
	}))
	// Holidays
	set("get_holiday", GetHolidayFunc(func(ctx context.Context, id int64) (Holiday, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Holiday{}, false, err
		}
		return getHoliday(ctx, pool, id)
	}))
	set("search_holidays", SearchHolidaysFunc(func(ctx context.Context, filter HolidayFilter) ([]Holiday, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return searchHolidays(ctx, pool, filter)
	}))
	set("create_holiday", CreateHolidayFunc(func(ctx context.Context, input HolidayWrite) (Holiday, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Holiday{}, err
		}
		return createHoliday(ctx, pool, input)
	}))
	set("update_holiday", UpdateHolidayFunc(func(ctx context.Context, id int64, input HolidayWrite) (Holiday, error) {
		pool, err := poolOf(app)
		if err != nil {
			return Holiday{}, err
		}
		return updateHoliday(ctx, pool, id, input)
	}))
	set("delete_holiday", DeleteHolidayFunc(func(ctx context.Context, id int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return deleteHoliday(ctx, pool, id)
	}))
	// Off blocks
	set("get_off_block", GetOffBlockFunc(func(ctx context.Context, id int64) (OffBlockRecord, bool, error) {
		pool, err := poolOf(app)
		if err != nil {
			return OffBlockRecord{}, false, err
		}
		return getOffBlock(ctx, pool, id)
	}))
	set("search_off_blocks", SearchOffBlocksFunc(func(ctx context.Context, filter OffBlockFilter) ([]OffBlockRecord, error) {
		pool, err := poolOf(app)
		if err != nil {
			return nil, err
		}
		return searchOffBlocks(ctx, pool, filter)
	}))
	set("create_off_block", CreateOffBlockFunc(func(ctx context.Context, input OffBlockWrite) (OffBlockRecord, error) {
		pool, err := poolOf(app)
		if err != nil {
			return OffBlockRecord{}, err
		}
		return createOffBlock(ctx, pool, input)
	}))
	set("update_off_block", UpdateOffBlockFunc(func(ctx context.Context, id int64, input OffBlockWrite) (OffBlockRecord, error) {
		pool, err := poolOf(app)
		if err != nil {
			return OffBlockRecord{}, err
		}
		return updateOffBlock(ctx, pool, id, input)
	}))
	set("delete_off_block", DeleteOffBlockFunc(func(ctx context.Context, id int64) error {
		pool, err := poolOf(app)
		if err != nil {
			return err
		}
		return deleteOffBlock(ctx, pool, id)
	}))
}
