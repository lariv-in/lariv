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
	registry.Add("hr_overtime", migration.Migration{
		Name:    "migrate_dedupe_and_drop_legacy_hr_overtime",
		Version: 3,
		Up:      hrOvertimeDropLegacyUp,
		Down:    func(ctx context.Context, tx pgx.Tx) error { return nil },
	})
	registry.Add("hr_overtime", migration.Migration{
		Name:    "add_user_salary_basis",
		Version: 4,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `
				CREATE TABLE IF NOT EXISTS hr_overtime.hr_overtime_user_settings (
					user_id bigint PRIMARY KEY REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
					salary_basis text NOT NULL DEFAULT 'base_salary' CHECK (salary_basis IN ('base_salary', 'net_monthly_salary_before_tax')),
					updated_at timestamptz NOT NULL DEFAULT now()
				)`)
			return err
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `DROP TABLE IF EXISTS hr_overtime.hr_overtime_user_settings`)
			return err
		},
	})
	registry.Add("hr_overtime", migration.Migration{
		Name:    "add_overtime_hourly_rate_expression",
		Version: 5,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			stmts := []string{
				`ALTER TABLE hr_overtime.hr_overtime_preferences ADD COLUMN IF NOT EXISTS hourly_rate_expression text NOT NULL DEFAULT ''`,
				`ALTER TABLE hr_overtime.hr_overtime_user_settings ADD COLUMN IF NOT EXISTS hourly_rate_expression text NOT NULL DEFAULT ''`,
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
				`ALTER TABLE hr_overtime.hr_overtime_user_settings DROP COLUMN IF EXISTS hourly_rate_expression`,
				`ALTER TABLE hr_overtime.hr_overtime_preferences DROP COLUMN IF EXISTS hourly_rate_expression`,
			}
			for _, s := range stmts {
				if _, err := tx.Exec(ctx, s); err != nil {
					return err
				}
			}
			return nil
		},
	})
	return nil
}

func hrOvertimeDropLegacyUp(ctx context.Context, tx pgx.Tx) error {
	// 1. Drop legacy CO tracker cursor table (superseded by hr_overtime.hr_overtime_entries).
	if _, err := tx.Exec(ctx, `DROP TABLE IF EXISTS hr_overtime.hr_employee_co_trackers`); err != nil {
		return err
	}

	// 2. Migrate & deduplicate legacy manual overtime applications + standalone approved rows
	//    into hr_overtime.hr_overtime_entries aggregated per (user_id, work_date).
	var hasApps, hasApproved, hasRejected bool
	_ = tx.QueryRow(ctx, `SELECT to_regclass('hr.hr_overtime_applications') IS NOT NULL`).Scan(&hasApps)
	_ = tx.QueryRow(ctx, `SELECT to_regclass('hr.hr_approved_overtimes') IS NOT NULL`).Scan(&hasApproved)
	_ = tx.QueryRow(ctx, `SELECT to_regclass('hr.hr_rejected_overtimes') IS NOT NULL`).Scan(&hasRejected)

	if hasApps || hasApproved {
		var parts []string
		if hasApps {
			selectApp := `SELECT o.user_id, (o.start_time AT TIME ZONE 'Asia/Kolkata')::date AS work_date,
				GREATEST(EXTRACT(EPOCH FROM (o.end_time - o.start_time))::bigint * 1000000000, 0) AS dur,
				'pending' AS status, NULL::bigint AS decided_by_id, NULL::timestamptz AS decided_at,
				COALESCE(o.reason, '') AS note
				FROM hr.hr_overtime_applications o`
			if hasApproved && hasRejected {
				selectApp = `SELECT o.user_id, (o.start_time AT TIME ZONE 'Asia/Kolkata')::date AS work_date,
					GREATEST(EXTRACT(EPOCH FROM (o.end_time - o.start_time))::bigint * 1000000000, 0) AS dur,
					CASE WHEN ao.id IS NOT NULL THEN 'approved' WHEN ro.id IS NOT NULL THEN 'rejected' ELSE 'pending' END AS status,
					COALESCE(ao.approved_by_id, ro.rejected_by_id) AS decided_by_id,
					COALESCE(ao.approved_at, ro.rejected_at) AS decided_at,
					COALESCE(o.reason, '') AS note
					FROM hr.hr_overtime_applications o
					LEFT JOIN hr.hr_approved_overtimes ao ON ao.overtime_application_id = o.id
					LEFT JOIN hr.hr_rejected_overtimes ro ON ro.overtime_application_id = o.id`
			} else if hasApproved {
				selectApp = `SELECT o.user_id, (o.start_time AT TIME ZONE 'Asia/Kolkata')::date AS work_date,
					GREATEST(EXTRACT(EPOCH FROM (o.end_time - o.start_time))::bigint * 1000000000, 0) AS dur,
					CASE WHEN ao.id IS NOT NULL THEN 'approved' ELSE 'pending' END AS status,
					ao.approved_by_id AS decided_by_id,
					ao.approved_at AS decided_at,
					COALESCE(o.reason, '') AS note
					FROM hr.hr_overtime_applications o
					LEFT JOIN hr.hr_approved_overtimes ao ON ao.overtime_application_id = o.id`
			}
			parts = append(parts, selectApp)
		}
		if hasApproved {
			standalone := `SELECT ao.user_id, (ao.start_time AT TIME ZONE 'Asia/Kolkata')::date AS work_date,
				GREATEST(EXTRACT(EPOCH FROM (ao.end_time - ao.start_time))::bigint * 1000000000, 0) AS dur,
				'approved' AS status, ao.approved_by_id AS decided_by_id, ao.approved_at AS decided_at,
				'Migrated approved overtime' AS note
				FROM hr.hr_approved_overtimes ao
				WHERE ao.overtime_application_id IS NULL`
			parts = append(parts, standalone)
		}
		unionSQL := `
			WITH legacy AS (` + parts[0]
		for _, p := range parts[1:] {
			unionSQL += ` UNION ALL ` + p
		}
		unionSQL += `),
			agg AS (
				SELECT
					user_id,
					work_date,
					SUM(dur)::bigint AS total_dur,
					CASE
						WHEN BOOL_OR(status = 'approved') THEN 'approved'
						WHEN BOOL_OR(status = 'pending') THEN 'pending'
						ELSE 'rejected'
					END AS final_status,
					(ARRAY_AGG(decided_by_id ORDER BY decided_at DESC NULLS LAST) FILTER (WHERE decided_by_id IS NOT NULL))[1] AS decided_by_id,
					MAX(decided_at) AS decided_at,
					COALESCE(STRING_AGG(DISTINCT NULLIF(TRIM(note), ''), '; '), '') AS decision_note
				FROM legacy
				GROUP BY user_id, work_date
			)
			INSERT INTO hr_overtime.hr_overtime_entries
			(created_at, updated_at, user_id, work_date, day_type, worked_duration, expected_duration,
			 overtime_duration, undertime_duration, multiplier, weighted_overtime, proposed_co, approved_co,
			 status, decided_by_id, decided_at, decision_note)
			SELECT now(), now(), user_id, work_date, 'working', total_dur, 0,
			       total_dur, 0, 1.0, total_dur, 0, 0,
			       final_status, decided_by_id, decided_at, decision_note
			FROM agg
			ON CONFLICT (user_id, work_date) DO NOTHING`
		if _, err := tx.Exec(ctx, unionSQL); err != nil {
			return err
		}
	}

	// 3. Drop legacy overtime tables.
	for _, stmt := range []string{
		`DROP TABLE IF EXISTS hr.hr_rejected_overtimes`,
		`DROP TABLE IF EXISTS hr.hr_approved_overtimes`,
		`DROP TABLE IF EXISTS hr.hr_overtime_applications`,
	} {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
