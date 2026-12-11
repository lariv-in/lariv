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
	registry.Add("hr_overtime", migration.Migration{
		Name:    "create_hr_overtime",
		Version: 1,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			stmts := []string{
				`CREATE SCHEMA IF NOT EXISTS hr_overtime`,
				`CREATE TABLE IF NOT EXISTS hr_overtime.hr_overtime_preferences (
					id bigint PRIMARY KEY,
					created_at timestamptz,
					updated_at timestamptz,
					minimum_overtime bigint,
					overtime_debounce bigint
				)`,
				`CREATE TABLE IF NOT EXISTS hr_overtime.hr_employee_co_trackers (
					id bigserial PRIMARY KEY,
					created_at timestamptz,
					updated_at timestamptz,
					employee_id bigint NOT NULL UNIQUE REFERENCES hr.hr_employees(id) ON DELETE CASCADE,
					last_leave_journal_id bigint UNIQUE REFERENCES hr.hr_leave_journal(id) ON DELETE SET NULL,
					last_calculated_at timestamptz NOT NULL
				)`,
			}
			for _, s := range stmts {
				if _, err := tx.Exec(ctx, s); err != nil {
					return err
				}
			}
			return nil
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			stmts := []string{
				`DROP TABLE IF EXISTS hr_overtime.hr_employee_co_trackers`,
				`DROP TABLE IF EXISTS hr_overtime.hr_overtime_preferences`,
			}
			for _, s := range stmts {
				if _, err := tx.Exec(ctx, s); err != nil {
					return err
				}
			}
			return nil
		},
	})
	registry.Add("hr_overtime", migration.Migration{
		Name:    "add_overtime_entries_ledger",
		Version: 2,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			stmts := []string{
				`ALTER TABLE hr_overtime.hr_overtime_preferences ADD COLUMN IF NOT EXISTS co_hours_per_day bigint`,
				`ALTER TABLE hr_overtime.hr_overtime_preferences ADD COLUMN IF NOT EXISTS allow_half_co boolean NOT NULL DEFAULT false`,
				`CREATE TABLE IF NOT EXISTS hr_overtime.hr_overtime_entries (
					id bigserial PRIMARY KEY,
					created_at timestamptz,
					updated_at timestamptz,
					user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
					work_date date NOT NULL,
					day_type text NOT NULL DEFAULT 'working',
					worked_duration bigint NOT NULL DEFAULT 0,
					expected_duration bigint NOT NULL DEFAULT 0,
					overtime_duration bigint NOT NULL DEFAULT 0,
					undertime_duration bigint NOT NULL DEFAULT 0,
					multiplier numeric(4,2) NOT NULL DEFAULT 1.0,
					weighted_overtime bigint NOT NULL DEFAULT 0,
					proposed_co numeric(5,2) NOT NULL DEFAULT 0,
					approved_co numeric(5,2) NOT NULL DEFAULT 0,
					status text NOT NULL DEFAULT 'pending',
					decided_by_id bigint REFERENCES users.users(id) ON DELETE SET NULL,
					decided_at timestamptz,
					decision_note text NOT NULL DEFAULT '',
					journal_entry_id bigint
				)`,
				`CREATE UNIQUE INDEX IF NOT EXISTS uix_hr_overtime_entries_user_date ON hr_overtime.hr_overtime_entries (user_id, work_date)`,
				`CREATE INDEX IF NOT EXISTS idx_hr_overtime_entries_status ON hr_overtime.hr_overtime_entries (status)`,
			}
			for _, s := range stmts {
				if _, err := tx.Exec(ctx, s); err != nil {
					return err
				}
			}
			return nil
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `DROP TABLE IF EXISTS hr_overtime.hr_overtime_entries`)
			return err
		},
	})
	return nil
}
