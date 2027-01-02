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
	registry.Add(Namespace, migration.Migration{
		Name:    "create_hr_salary",
		Version: 1,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			defaultJSON, err := DefaultKTPLSalaryStructureJSON()
			if err != nil {
				return err
			}
			stmts := []string{
				`CREATE SCHEMA IF NOT EXISTS hr_salary`,
				`CREATE TABLE IF NOT EXISTS hr_salary.hr_salary_preferences (
					id bigint PRIMARY KEY,
					created_at timestamptz,
					updated_at timestamptz,
					default_salary_structure jsonb NOT NULL DEFAULT '[]'::jsonb,
					default_hourly_salary text NOT NULL DEFAULT '',
					default_daily_salary text NOT NULL DEFAULT ''
				)`,
				`CREATE TABLE IF NOT EXISTS hr_salary.hr_salary_structures (
					id bigserial PRIMARY KEY,
					created_at timestamptz,
					updated_at timestamptz,
					employee_id bigint NOT NULL UNIQUE REFERENCES hr.hr_employees(id) ON DELETE CASCADE ON UPDATE CASCADE,
					basic_salary numeric NOT NULL DEFAULT 0 CHECK (basic_salary >= 0),
					salary_structure jsonb NOT NULL DEFAULT '[]'::jsonb,
					hourly_salary text NOT NULL DEFAULT '',
					daily_salary text NOT NULL DEFAULT ''
				)`,
			}
			for _, s := range stmts {
				if _, err := tx.Exec(ctx, s); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO hr_salary.hr_salary_preferences (id, created_at, updated_at, default_salary_structure, default_hourly_salary, default_daily_salary)
				VALUES (1, now(), now(), $1::jsonb, '', '')
				ON CONFLICT (id) DO NOTHING`, defaultJSON); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO hr_salary.hr_salary_structures (created_at, updated_at, employee_id, basic_salary, salary_structure, hourly_salary, daily_salary)
				SELECT now(), now(), id, 0, '[]'::jsonb, '', ''
				FROM hr.hr_employees
				ON CONFLICT (employee_id) DO NOTHING`); err != nil {
				return err
			}
			return nil
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			for _, s := range []string{
				`DROP TABLE IF EXISTS hr_salary.hr_salary_structures`,
				`DROP TABLE IF EXISTS hr_salary.hr_salary_preferences`,
			} {
				if _, err := tx.Exec(ctx, s); err != nil {
					return err
				}
			}
			return nil
		},
	})
	return nil
}
