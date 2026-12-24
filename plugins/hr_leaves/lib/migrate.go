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
	registry.Add("hr_leaves", migration.Migration{
		Name:    "create_hr_leaves_configurable",
		Version: 1,
		Up:      hrLeavesUp,
		Down:    hrLeavesDown,
	})
	registry.Add("hr_leaves", migration.Migration{
		Name:    "drop_hr_leave_types_entity",
		Version: 2,
		Up:      hrLeavesDropTypesUp,
		Down:    func(ctx context.Context, tx pgx.Tx) error { return nil },
	})
	registry.Add("hr_leaves", migration.Migration{
		Name:    "add_employee_leave_allocations",
		Version: 3,
		Up:      hrLeavesAllocationsUp,
		Down:    hrLeavesAllocationsDown,
	})
	return nil
}

func hrLeavesUp(ctx context.Context, tx pgx.Tx) error {
	stmts := []string{
		`CREATE SCHEMA IF NOT EXISTS hr_leaves`,
		`CREATE TABLE IF NOT EXISTS hr_leaves.hr_leave_applications (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			applied_by_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
			leave_type text NOT NULL,
			start_date date NOT NULL,
			end_date date NOT NULL,
			day_part text NOT NULL DEFAULT 'full',
			working_days numeric(5,2) NOT NULL DEFAULT 1,
			reason text NOT NULL DEFAULT '',
			status text NOT NULL DEFAULT 'pending',
			decided_by_id bigint REFERENCES users.users(id) ON DELETE SET NULL,
			decided_at timestamptz,
			decision_reason text
		)`,
		`CREATE INDEX IF NOT EXISTS idx_hr_leaves_apps_user ON hr_leaves.hr_leave_applications (applied_by_id)`,
		`CREATE INDEX IF NOT EXISTS idx_hr_leaves_apps_status ON hr_leaves.hr_leave_applications (status)`,
		`CREATE INDEX IF NOT EXISTS idx_hr_leaves_apps_dates ON hr_leaves.hr_leave_applications (start_date, end_date)`,
		`CREATE TABLE IF NOT EXISTS hr_leaves.hr_leave_journal (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
			leave_type text NOT NULL,
			application_id bigint REFERENCES hr_leaves.hr_leave_applications(id) ON DELETE SET NULL,
			datetime timestamptz NOT NULL,
			amount numeric(6,2) NOT NULL,
			note text NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_hr_leaves_journal_user_type ON hr_leaves.hr_leave_journal (user_id, leave_type)`,
		`CREATE TABLE IF NOT EXISTS hr_leaves.hr_leave_accrual_runs (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			leave_type text NOT NULL,
			period_key text NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uix_hr_leaves_accrual_runs_type_period ON hr_leaves.hr_leave_accrual_runs (leave_type, period_key)`,
		`CREATE TABLE IF NOT EXISTS hr_leaves.hr_leave_attendance_uses (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
			leave_type text NOT NULL,
			attendance_date date NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uix_hr_leaves_att_uses_user_type_date ON hr_leaves.hr_leave_attendance_uses (user_id, leave_type, attendance_date)`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(ctx, s); err != nil {
			return err
		}
	}

	// Migrate legacy hr.hr_leave_applications -> hr_leaves.hr_leave_applications
	var appCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr_leaves.hr_leave_applications`).Scan(&appCount); err != nil {
		return err
	}
	if appCount == 0 {
		var hasLegacyApps bool
		_ = tx.QueryRow(ctx, `SELECT to_regclass('hr.hr_leave_applications') IS NOT NULL`).Scan(&hasLegacyApps)
		if hasLegacyApps {
			if _, err := tx.Exec(ctx, `
				INSERT INTO hr_leaves.hr_leave_applications
				(id, created_at, updated_at, applied_by_id, leave_type, start_date, end_date, day_part, working_days, reason, status, decided_by_id, decided_at, decision_reason)
				SELECT a.id, a.created_at, a.updated_at, a.applied_by_id, a.leave_type, a.date, a.date, 'full', 1, COALESCE(a.reason, ''),
					CASE
						WHEN ap.id IS NOT NULL THEN 'approved'
						WHEN rj.id IS NOT NULL THEN 'rejected'
						ELSE 'pending'
					END,
					COALESCE(ap.approved_by_id, rj.rejected_by_id),
					COALESCE(ap.approved_at, rj.rejected_at),
					rj.reason
				FROM hr.hr_leave_applications a
				LEFT JOIN hr.hr_approved_leaves ap ON ap.leave_application_id = a.id
				LEFT JOIN hr.hr_rejected_leaves rj ON rj.leave_application_id = a.id
				WHERE a.leave_type <> ''
			`); err != nil {
				return err
			}
			_, _ = tx.Exec(ctx, `SELECT setval(pg_get_serial_sequence('hr_leaves.hr_leave_applications', 'id'), COALESCE((SELECT MAX(id) FROM hr_leaves.hr_leave_applications), 1))`)
		}
	}

	// Migrate legacy hr.hr_leave_journal -> hr_leaves.hr_leave_journal
	var jCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr_leaves.hr_leave_journal`).Scan(&jCount); err != nil {
		return err
	}
	if jCount == 0 {
		var hasLegacyJournal bool
		_ = tx.QueryRow(ctx, `SELECT to_regclass('hr.hr_leave_journal') IS NOT NULL`).Scan(&hasLegacyJournal)
		if hasLegacyJournal {
			if _, err := tx.Exec(ctx, `
				INSERT INTO hr_leaves.hr_leave_journal (id, created_at, user_id, leave_type, datetime, amount, note)
				SELECT j.id, j.created_at, j.user_id, j.leave_type, j.datetime, j.amount::numeric(6,2), 'Migrated'
				FROM hr.hr_leave_journal j
				WHERE j.leave_type <> ''
			`); err != nil {
				return err
			}
			_, _ = tx.Exec(ctx, `SELECT setval(pg_get_serial_sequence('hr_leaves.hr_leave_journal', 'id'), COALESCE((SELECT MAX(id) FROM hr_leaves.hr_leave_journal), 1))`)
		}
	}

	// Migrate legacy accrual runs & attendance uses
	var runCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr_leaves.hr_leave_accrual_runs`).Scan(&runCount); err != nil {
		return err
	}
	if runCount == 0 {
		var hasLegacyRuns bool
		_ = tx.QueryRow(ctx, `SELECT to_regclass('hr.hr_leave_evaluation_runs') IS NOT NULL`).Scan(&hasLegacyRuns)
		if hasLegacyRuns {
			_, _ = tx.Exec(ctx, `
				INSERT INTO hr_leaves.hr_leave_accrual_runs (created_at, leave_type, period_key)
				SELECT r.created_at, r.leave_type, r.period_key
				FROM hr.hr_leave_evaluation_runs r
				WHERE r.leave_type <> ''
				ON CONFLICT DO NOTHING
			`)
		}
	}

	var useCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM hr_leaves.hr_leave_attendance_uses`).Scan(&useCount); err != nil {
		return err
	}
	if useCount == 0 {
		var hasLegacyUses bool
		_ = tx.QueryRow(ctx, `SELECT to_regclass('hr.hr_leave_attendance_uses') IS NOT NULL`).Scan(&hasLegacyUses)
		if hasLegacyUses {
			_, _ = tx.Exec(ctx, `
				INSERT INTO hr_leaves.hr_leave_attendance_uses (created_at, user_id, leave_type, attendance_date)
				SELECT u.created_at, u.user_id, u.leave_type, u.attendance_date
				FROM hr.hr_leave_attendance_uses u
				WHERE u.leave_type <> ''
				ON CONFLICT DO NOTHING
			`)
		}
	}

	return nil
}

// hrLeavesDropTypesUp collapses the legacy hr_leaves.hr_leave_types table into
// text leave_type code columns on all four hr_leaves tables and drops the table.
func hrLeavesDropTypesUp(ctx context.Context, tx pgx.Tx) error {
	var hasTypes bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass('hr_leaves.hr_leave_types') IS NOT NULL`).Scan(&hasTypes); err != nil {
		return err
	}
	if !hasTypes {
		return nil
	}
	stmts := []string{
		`ALTER TABLE hr_leaves.hr_leave_applications ADD COLUMN IF NOT EXISTS leave_type text`,
		`UPDATE hr_leaves.hr_leave_applications a SET leave_type = lt.code FROM hr_leaves.hr_leave_types lt WHERE lt.id = a.leave_type_id AND a.leave_type IS NULL`,
		`ALTER TABLE hr_leaves.hr_leave_applications ALTER COLUMN leave_type SET NOT NULL`,
		`ALTER TABLE hr_leaves.hr_leave_applications DROP COLUMN IF EXISTS leave_type_id`,

		`ALTER TABLE hr_leaves.hr_leave_journal ADD COLUMN IF NOT EXISTS leave_type text`,
		`UPDATE hr_leaves.hr_leave_journal j SET leave_type = lt.code FROM hr_leaves.hr_leave_types lt WHERE lt.id = j.leave_type_id AND j.leave_type IS NULL`,
		`ALTER TABLE hr_leaves.hr_leave_journal ALTER COLUMN leave_type SET NOT NULL`,
		`DROP INDEX IF EXISTS hr_leaves.idx_hr_leaves_journal_user_type`,
		`ALTER TABLE hr_leaves.hr_leave_journal DROP COLUMN IF EXISTS leave_type_id`,
		`CREATE INDEX IF NOT EXISTS idx_hr_leaves_journal_user_type ON hr_leaves.hr_leave_journal (user_id, leave_type)`,

		`ALTER TABLE hr_leaves.hr_leave_accrual_runs ADD COLUMN IF NOT EXISTS leave_type text`,
		`UPDATE hr_leaves.hr_leave_accrual_runs r SET leave_type = lt.code FROM hr_leaves.hr_leave_types lt WHERE lt.id = r.leave_type_id AND r.leave_type IS NULL`,
		`ALTER TABLE hr_leaves.hr_leave_accrual_runs ALTER COLUMN leave_type SET NOT NULL`,
		`DROP INDEX IF EXISTS hr_leaves.uix_hr_leaves_accrual_runs_type_period`,
		`ALTER TABLE hr_leaves.hr_leave_accrual_runs DROP COLUMN IF EXISTS leave_type_id`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uix_hr_leaves_accrual_runs_type_period ON hr_leaves.hr_leave_accrual_runs (leave_type, period_key)`,

		`ALTER TABLE hr_leaves.hr_leave_attendance_uses ADD COLUMN IF NOT EXISTS leave_type text`,
		`UPDATE hr_leaves.hr_leave_attendance_uses u SET leave_type = lt.code FROM hr_leaves.hr_leave_types lt WHERE lt.id = u.leave_type_id AND u.leave_type IS NULL`,
		`ALTER TABLE hr_leaves.hr_leave_attendance_uses ALTER COLUMN leave_type SET NOT NULL`,
		`DROP INDEX IF EXISTS hr_leaves.uix_hr_leaves_att_uses_user_type_date`,
		`ALTER TABLE hr_leaves.hr_leave_attendance_uses DROP COLUMN IF EXISTS leave_type_id`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uix_hr_leaves_att_uses_user_type_date ON hr_leaves.hr_leave_attendance_uses (user_id, leave_type, attendance_date)`,

		`DROP TABLE IF EXISTS hr_leaves.hr_leave_types`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

func hrLeavesAllocationsUp(ctx context.Context, tx pgx.Tx) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS hr_leaves.hr_employee_leave_allocations (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
			leave_type text NOT NULL,
			enabled boolean,
			accrual_amount numeric(6,2),
			schedule_kind text,
			schedule_month int,
			schedule_day text,
			consecutive_required bigint,
			max_balance numeric(6,2)
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uix_hr_leaves_emp_alloc_user_type ON hr_leaves.hr_employee_leave_allocations (user_id, leave_type)`,
		`CREATE TABLE IF NOT EXISTS hr_leaves.hr_leave_employee_accrual_runs (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
			leave_type text NOT NULL,
			period_key text NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS uix_hr_leaves_emp_accrual_runs_user_type_period ON hr_leaves.hr_leave_employee_accrual_runs (user_id, leave_type, period_key)`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

func hrLeavesAllocationsDown(ctx context.Context, tx pgx.Tx) error {
	stmts := []string{
		`DROP TABLE IF EXISTS hr_leaves.hr_leave_employee_accrual_runs`,
		`DROP TABLE IF EXISTS hr_leaves.hr_employee_leave_allocations`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

func hrLeavesDown(ctx context.Context, tx pgx.Tx) error {
	stmts := []string{
		`DROP TABLE IF EXISTS hr_leaves.hr_leave_attendance_uses`,
		`DROP TABLE IF EXISTS hr_leaves.hr_leave_accrual_runs`,
		`DROP TABLE IF EXISTS hr_leaves.hr_leave_journal`,
		`DROP TABLE IF EXISTS hr_leaves.hr_leave_applications`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(ctx, s); err != nil {
			return err
		}
	}
	return nil
}
