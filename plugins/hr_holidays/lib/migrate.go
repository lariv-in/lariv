package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func installMigration(app *core.App) error {
	registry, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || registry == nil {
		return errors.New("migrations not found in the app bus; is lariv.migration installed?")
	}
	registry.Add("hr_holidays", migration.Migration{
		Name:    "create_hr_holidays_calendar",
		Version: 1,
		Up:      hrHolidaysUp,
		Down:    hrHolidaysDown,
	})
	registry.Add("hr_holidays", migration.Migration{
		Name:    "migrate_dedupe_and_drop_legacy_hr_holidays",
		Version: 2,
		Up:      hrHolidaysDropLegacyUp,
		Down:    func(ctx context.Context, tx pgx.Tx) error { return nil },
	})
	return nil
}

func hrHolidaysDropLegacyUp(ctx context.Context, tx pgx.Tx) error {
	var hasLegacy bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass('hr.hr_holidays') IS NOT NULL`).Scan(&hasLegacy); err != nil {
		return err
	}
	if !hasLegacy {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO hr_holidays.hr_holidays (created_at, updated_at, title, description, date, kind)
		SELECT DISTINCT ON (l.title, l.date)
			l.created_at, l.updated_at, l.title, COALESCE(l.description, ''), l.date, 'public_holiday'
		FROM hr.hr_holidays l
		WHERE NOT EXISTS (
			SELECT 1 FROM hr_holidays.hr_holidays h
			WHERE h.title = l.title AND h.date = l.date AND h.kind = 'public_holiday'
		)
		ORDER BY l.title, l.date, l.id ASC
	`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DROP TABLE IF EXISTS hr.hr_holidays`); err != nil {
		return err
	}
	return nil
}

func hrHolidaysUp(ctx context.Context, tx pgx.Tx) error {
	stmts := []string{
		`CREATE SCHEMA IF NOT EXISTS hr_holidays`,
		`CREATE TABLE IF NOT EXISTS hr_holidays.hr_work_schedules (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			name text NOT NULL,
			is_default boolean NOT NULL DEFAULT false,
			timezone text NOT NULL DEFAULT 'Asia/Kolkata',
			weekly_off_days smallint[] NOT NULL DEFAULT '{0}',
			work_start time,
			work_end time,
			expected_hours bigint,
			auto_timeout bigint,
			weekend_ot_multiplier numeric(4,2) NOT NULL DEFAULT 1.0,
			holiday_ot_multiplier numeric(4,2) NOT NULL DEFAULT 1.0
		)`,
		`CREATE TABLE IF NOT EXISTS hr_holidays.hr_holidays (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			title text NOT NULL,
			description text NOT NULL DEFAULT '',
			date date NOT NULL,
			kind text NOT NULL DEFAULT 'public_holiday'
		)`,
		`CREATE INDEX IF NOT EXISTS idx_hr_holidays_cal_date ON hr_holidays.hr_holidays (date)`,
		`CREATE TABLE IF NOT EXISTS hr_holidays.hr_off_blocks (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			user_id bigint REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
			title text NOT NULL,
			kind text NOT NULL DEFAULT 'unscheduled_day_off',
			start_time timestamptz NOT NULL,
			end_time timestamptz NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_hr_off_blocks_range ON hr_holidays.hr_off_blocks (start_time, end_time)`,
		`CREATE INDEX IF NOT EXISTS idx_hr_off_blocks_user_range ON hr_holidays.hr_off_blocks (user_id, start_time, end_time)`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(ctx, s); err != nil {
			return err
		}
	}

	// Seed default work schedule if none exists, inheriting shift_duration and default_timezone from hr.hr_preferences if available.
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr_holidays.hr_work_schedules`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		var shiftDuration *int64
		var tz string
		_ = tx.QueryRow(ctx, `SELECT shift_duration, COALESCE(NULLIF(default_timezone, ''), 'Asia/Kolkata') FROM hr.hr_preferences WHERE id = 1`).Scan(&shiftDuration, &tz)
		if tz == "" {
			tz = "Asia/Kolkata"
		}
		var schedID int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO hr_holidays.hr_work_schedules
			 (created_at, updated_at, name, is_default, timezone, weekly_off_days, auto_timeout, weekend_ot_multiplier, holiday_ot_multiplier)
			 VALUES (now(), now(), 'Default', true, $1, '{0}', $2, 1.0, 1.0)
			 RETURNING id`,
			tz, shiftDuration,
		).Scan(&schedID); err != nil {
			return err
		}
		_, _ = tx.Exec(ctx, `UPDATE hr.hr_preferences SET default_schedule_id = $1 WHERE id = 1 AND default_schedule_id IS NULL`, schedID)
	}

	// Migrate existing holidays from hr.hr_holidays if present and hr_holidays.hr_holidays is empty.
	var holCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr_holidays.hr_holidays`).Scan(&holCount); err != nil {
		return err
	}
	if holCount == 0 {
		var hasLegacy bool
		if err := tx.QueryRow(ctx, `SELECT to_regclass('hr.hr_holidays') IS NOT NULL`).Scan(&hasLegacy); err == nil && hasLegacy {
			if _, err := tx.Exec(ctx, `
				INSERT INTO hr_holidays.hr_holidays (created_at, updated_at, title, description, date, kind)
				SELECT created_at, updated_at, title, COALESCE(description, ''), date, 'public_holiday'
				FROM hr.hr_holidays
			`); err != nil {
				return err
			}
		}
	}

	// Migrate existing off_hours from hr_off_days if present and hr_holidays.hr_off_blocks is empty.
	var offCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr_holidays.hr_off_blocks`).Scan(&offCount); err != nil {
		return err
	}
	if offCount == 0 {
		var hasGlobal bool
		if err := tx.QueryRow(ctx, `SELECT to_regclass('hr_off_days.hr_off_hours') IS NOT NULL`).Scan(&hasGlobal); err == nil && hasGlobal {
			if _, err := tx.Exec(ctx, `
				INSERT INTO hr_holidays.hr_off_blocks (created_at, updated_at, user_id, title, kind, start_time, end_time)
				SELECT created_at, updated_at, NULL, title, 'unscheduled_day_off', start_time, end_time
				FROM hr_off_days.hr_off_hours
			`); err != nil {
				return err
			}
		}
		var hasUser bool
		if err := tx.QueryRow(ctx, `SELECT to_regclass('hr_off_days.hr_user_off_hours') IS NOT NULL`).Scan(&hasUser); err == nil && hasUser {
			if _, err := tx.Exec(ctx, `
				INSERT INTO hr_holidays.hr_off_blocks (created_at, updated_at, user_id, title, kind, start_time, end_time)
				SELECT created_at, updated_at, user_id, title, 'unscheduled_day_off', start_time, end_time
				FROM hr_off_days.hr_user_off_hours
			`); err != nil {
				return err
			}
		}
	}

	return nil
}

func hrHolidaysDown(ctx context.Context, tx pgx.Tx) error {
	stmts := []string{
		`DROP TABLE IF EXISTS hr_holidays.hr_off_blocks`,
		`DROP TABLE IF EXISTS hr_holidays.hr_holidays`,
		`DROP TABLE IF EXISTS hr_holidays.hr_work_schedules`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(ctx, s); err != nil {
			return err
		}
	}
	return nil
}
