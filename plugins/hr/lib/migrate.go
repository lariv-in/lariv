package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

// installMigration registers one final-schema v1 migration for schema "hr".
func installMigration(app *core.App) error {
	registry, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || registry == nil {
		return errors.New("migrations not found in the app bus; is lariv.migration installed?")
	}
	registry.Add("hr", migration.Migration{
		Name:    "create_hr",
		Version: 1,
		Up:      hrUp,
		Down:    hrDown,
	})
	registry.Add("hr", migration.Migration{
		Name:    "add_employee_resume_vnode_id",
		Version: 2,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			stmts := []string{
				`ALTER TABLE hr.hr_employees ADD COLUMN IF NOT EXISTS resume_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL`,
				`CREATE INDEX IF NOT EXISTS idx_hr_employees_resume_vnode_id ON hr.hr_employees (resume_vnode_id)`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(ctx, stmt); err != nil {
					return err
				}
			}
			return nil
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `ALTER TABLE hr.hr_employees DROP COLUMN IF EXISTS resume_vnode_id`)
			return err
		},
	})
	registry.Add("hr", migration.Migration{
		Name:    "add_shift_duration_to_hr_preferences",
		Version: 3,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `ALTER TABLE hr.hr_preferences ADD COLUMN IF NOT EXISTS shift_duration bigint`)
			return err
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `ALTER TABLE hr.hr_preferences DROP COLUMN IF EXISTS shift_duration`)
			return err
		},
	})
	registry.Add("hr", migration.Migration{
		Name:    "add_working_hours_to_hr_employees",
		Version: 4,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `ALTER TABLE hr.hr_employees ADD COLUMN IF NOT EXISTS working_hours bigint`)
			return err
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `ALTER TABLE hr.hr_employees DROP COLUMN IF EXISTS working_hours`)
			return err
		},
	})
	registry.Add("hr", migration.Migration{
		Name:    "add_schedule_and_timezone_to_hr",
		Version: 5,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			stmts := []string{
				`ALTER TABLE hr.hr_employees ADD COLUMN IF NOT EXISTS schedule_id bigint`,
				`ALTER TABLE hr.hr_preferences ADD COLUMN IF NOT EXISTS default_timezone text NOT NULL DEFAULT 'Asia/Kolkata'`,
				`ALTER TABLE hr.hr_preferences ADD COLUMN IF NOT EXISTS default_schedule_id bigint`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(ctx, stmt); err != nil {
					return err
				}
			}
			return nil
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			stmts := []string{
				`ALTER TABLE hr.hr_preferences DROP COLUMN IF EXISTS default_schedule_id`,
				`ALTER TABLE hr.hr_preferences DROP COLUMN IF EXISTS default_timezone`,
				`ALTER TABLE hr.hr_employees DROP COLUMN IF EXISTS schedule_id`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(ctx, stmt); err != nil {
					return err
				}
			}
			return nil
		},
	})
	registry.Add("hr", migration.Migration{
		Name:    "drop_employee_work_times",
		Version: 6,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			stmts := []string{
				`ALTER TABLE hr.hr_employees DROP COLUMN IF EXISTS work_start`,
				`ALTER TABLE hr.hr_employees DROP COLUMN IF EXISTS work_end`,
				`ALTER TABLE hr.hr_employees DROP COLUMN IF EXISTS working_hours`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(ctx, stmt); err != nil {
					return err
				}
			}
			return nil
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			stmts := []string{
				`ALTER TABLE hr.hr_employees ADD COLUMN IF NOT EXISTS work_start time`,
				`ALTER TABLE hr.hr_employees ADD COLUMN IF NOT EXISTS work_end time`,
				`ALTER TABLE hr.hr_employees ADD COLUMN IF NOT EXISTS working_hours bigint`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(ctx, stmt); err != nil {
					return err
				}
			}
			return nil
		},
	})
	registry.Add("hr", migration.Migration{
		Name:    "drop_employee_user_copy_columns",
		Version: 7,
		Up: func(ctx context.Context, tx pgx.Tx) error {
			stmts := []string{
				`ALTER TABLE hr.hr_employees DROP COLUMN IF EXISTS name`,
				`ALTER TABLE hr.hr_employees DROP COLUMN IF EXISTS mobile`,
				`ALTER TABLE hr.hr_employees DROP COLUMN IF EXISTS email`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(ctx, stmt); err != nil {
					return err
				}
			}
			return nil
		},
		Down: func(ctx context.Context, tx pgx.Tx) error {
			stmts := []string{
				`ALTER TABLE hr.hr_employees ADD COLUMN IF NOT EXISTS name text`,
				`ALTER TABLE hr.hr_employees ADD COLUMN IF NOT EXISTS mobile text`,
				`ALTER TABLE hr.hr_employees ADD COLUMN IF NOT EXISTS email text`,
			}
			for _, stmt := range stmts {
				if _, err := tx.Exec(ctx, stmt); err != nil {
					return err
				}
			}
			return nil
		},
	})
	return nil
}

var hrStatements = []string{
	`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
	`CREATE EXTENSION IF NOT EXISTS postgis WITH SCHEMA public`,

	// enum
	`CREATE TYPE hr.hr_blood_group AS ENUM ('A+','A-','B+','B-','AB+','AB-','O+','O-')`,

	// job forms
	`CREATE TABLE hr_job_forms (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		updated_at timestamptz,
		job_title text NOT NULL,
		salary_range text,
		experience_required text,
		description text NOT NULL,
		questions jsonb NOT NULL DEFAULT '[]'
	)`,

	// applicants
	`CREATE TABLE hr_applicants (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		updated_at timestamptz,
		user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE,
		name text NOT NULL,
		mobile text NOT NULL,
		email text NOT NULL,
		date_of_birth timestamptz,
		gender varchar(32),
		resume_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL,
		job_form_id bigint REFERENCES hr.hr_job_forms(id) ON DELETE SET NULL,
		remarks text,
		address text,
		answers jsonb NOT NULL DEFAULT '[]'
	)`,
	`CREATE INDEX idx_hr_applicants_user_id ON hr_applicants (user_id)`,
	`CREATE INDEX idx_hr_applicants_resume_vnode_id ON hr_applicants (resume_vnode_id)`,
	`CREATE INDEX idx_hr_applicants_job_form_id ON hr_applicants (job_form_id)`,

	// employees
	`CREATE TABLE hr_employees (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		updated_at timestamptz,
		user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE,
		employee_code text NOT NULL DEFAULT '',
		manager_id bigint REFERENCES users.users(id) ON DELETE SET NULL ON UPDATE CASCADE,
		verified boolean NOT NULL DEFAULT false,
		fathers_name text,
		date_of_birth date,
		gender varchar(32),
		marital_status text,
		nationality text,
		is_disabled boolean,
		disability_type text,
		photograph_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL,
		blood_group hr.hr_blood_group,
		identification_mark text,
		present_address text,
		present_pin_code text,
		permanent_address text,
		permanent_pin_code text,
		emergency_contact_name text,
		emergency_contact_relation text,
		emergency_contact_mobile text,
		pf_number text,
		aadhar_number text,
		pan_number text,
		aadhar_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL,
		pan_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL,
		passport_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL,
		resume_vnode_id bigint REFERENCES filesystem.filesystem_nodes(id) ON DELETE SET NULL,
		account_holder_name text,
		account_number text,
		account_ifsc_code text,
		account_type text,
		qualifications text,
		date_of_joining date,
		probation_end_date date,
		work_start time,
		work_end time,
		base_salary numeric(19,6),
		hourly_wage numeric(19,6)
	)`,
	`CREATE INDEX idx_hr_employees_user_id ON hr_employees (user_id)`,
	`CREATE INDEX idx_hr_employees_manager_id ON hr_employees (manager_id)`,
	`CREATE INDEX idx_hr_employees_photograph_vnode_id ON hr_employees (photograph_vnode_id)`,
	`CREATE INDEX idx_hr_employees_aadhar_vnode_id ON hr_employees (aadhar_vnode_id)`,
	`CREATE INDEX idx_hr_employees_pan_vnode_id ON hr_employees (pan_vnode_id)`,
	`CREATE INDEX idx_hr_employees_passport_vnode_id ON hr_employees (passport_vnode_id)`,
	`CREATE INDEX idx_hr_employees_resume_vnode_id ON hr_employees (resume_vnode_id)`,
	`CREATE UNIQUE INDEX uix_hr_employees_employee_code ON hr_employees (employee_code) WHERE employee_code <> ''`,

	// ex employees
	`CREATE TABLE hr_ex_employees (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE,
		name text NOT NULL,
		mobile text NOT NULL,
		email text NOT NULL,
		terminated_at timestamptz NOT NULL
	)`,
	`CREATE INDEX idx_hr_ex_employees_user_id ON hr_ex_employees (user_id)`,

	// holidays
	`CREATE TABLE hr_holidays (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		updated_at timestamptz,
		title text NOT NULL,
		description text NOT NULL,
		date date NOT NULL
	)`,
	`CREATE INDEX idx_hr_holidays_date ON hr_holidays (date)`,

	// attendance
	`CREATE TABLE hr_attendances (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		updated_at timestamptz,
		user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
		started_at timestamptz NOT NULL,
		ended_at timestamptz,
		started_position public.geography(Point,4326),
		ended_position public.geography(Point,4326)
	)`,
	`CREATE INDEX idx_hr_attendances_user_id ON hr_attendances (user_id)`,

	// leaves
	`CREATE TABLE hr_leave_applications (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		updated_at timestamptz,
		applied_by_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
		date date NOT NULL,
		reason text NOT NULL,
		leave_type varchar(32) NOT NULL
	)`,
	`CREATE INDEX idx_hr_leave_applications_applied_by_id ON hr_leave_applications (applied_by_id)`,
	`CREATE INDEX idx_hr_leave_applications_date ON hr_leave_applications (date)`,

	`CREATE TABLE hr_approved_leaves (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		leave_application_id bigint NOT NULL UNIQUE REFERENCES hr.hr_leave_applications(id) ON DELETE CASCADE ON UPDATE CASCADE,
		approved_by_id bigint NOT NULL REFERENCES users.users(id) ON DELETE RESTRICT ON UPDATE CASCADE,
		approved_at timestamptz NOT NULL
	)`,
	`CREATE INDEX idx_hr_approved_leaves_approved_by_id ON hr_approved_leaves (approved_by_id)`,

	`CREATE TABLE hr_rejected_leaves (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		leave_application_id bigint NOT NULL UNIQUE REFERENCES hr.hr_leave_applications(id) ON DELETE CASCADE ON UPDATE CASCADE,
		rejected_by_id bigint NOT NULL REFERENCES users.users(id) ON DELETE RESTRICT ON UPDATE CASCADE,
		rejected_at timestamptz NOT NULL,
		reason text
	)`,
	`CREATE INDEX idx_hr_rejected_leaves_rejected_by_id ON hr_rejected_leaves (rejected_by_id)`,

	`CREATE TABLE hr_leave_journal (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
		datetime timestamptz NOT NULL,
		leave_type varchar(32) NOT NULL,
		amount bigint NOT NULL
	)`,
	`CREATE INDEX idx_hr_leave_journal_user_id_leave_type ON hr_leave_journal (user_id, leave_type)`,

	// leave calc
	`CREATE TABLE hr_leave_calc_preferences (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		updated_at timestamptz,
		leave_type varchar(32) NOT NULL UNIQUE,
		consecutive_required bigint NOT NULL,
		leave_allocated bigint NOT NULL,
		schedule_kind varchar(16) NOT NULL,
		month integer,
		day_spec varchar(8) NOT NULL,
		timezone varchar(64) NOT NULL
	)`,

	`CREATE TABLE hr_leave_attendance_uses (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		updated_at timestamptz,
		user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
		leave_type varchar(32) NOT NULL,
		attendance_date date NOT NULL
	)`,
	`CREATE UNIQUE INDEX uix_hr_leave_attendance_uses_user_type_date ON hr_leave_attendance_uses (user_id, leave_type, attendance_date)`,

	`CREATE TABLE hr_leave_evaluation_runs (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		updated_at timestamptz,
		leave_type varchar(32) NOT NULL,
		period_key varchar(32) NOT NULL
	)`,
	`CREATE UNIQUE INDEX uix_hr_leave_evaluation_runs_type_period ON hr_leave_evaluation_runs (leave_type, period_key)`,

	// overtime
	`CREATE TABLE hr_overtime_applications (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		updated_at timestamptz,
		user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
		start_time timestamptz NOT NULL,
		end_time timestamptz NOT NULL,
		reason text
	)`,
	`CREATE INDEX idx_hr_overtime_applications_user_id ON hr_overtime_applications (user_id)`,
	`CREATE INDEX idx_hr_overtime_applications_start_time ON hr_overtime_applications (start_time)`,

	`CREATE TABLE hr_approved_overtimes (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		user_id bigint NOT NULL REFERENCES users.users(id) ON DELETE CASCADE ON UPDATE CASCADE,
		start_time timestamptz NOT NULL,
		end_time timestamptz NOT NULL,
		approved_by_id bigint NOT NULL REFERENCES users.users(id) ON DELETE RESTRICT ON UPDATE CASCADE,
		approved_at timestamptz NOT NULL,
		overtime_application_id bigint UNIQUE REFERENCES hr.hr_overtime_applications(id) ON DELETE SET NULL ON UPDATE CASCADE
	)`,
	`CREATE INDEX idx_hr_approved_overtimes_user_id ON hr_approved_overtimes (user_id)`,
	`CREATE INDEX idx_hr_approved_overtimes_approved_by_id ON hr_approved_overtimes (approved_by_id)`,

	`CREATE TABLE hr_rejected_overtimes (
		id bigserial PRIMARY KEY,
		created_at timestamptz,
		overtime_application_id bigint NOT NULL UNIQUE REFERENCES hr.hr_overtime_applications(id) ON DELETE CASCADE ON UPDATE CASCADE,
		rejected_by_id bigint NOT NULL REFERENCES users.users(id) ON DELETE RESTRICT ON UPDATE CASCADE,
		rejected_at timestamptz NOT NULL
	)`,
	`CREATE INDEX idx_hr_rejected_overtimes_rejected_by_id ON hr_rejected_overtimes (rejected_by_id)`,

	// preferences singleton
	`CREATE TABLE hr_preferences (
		id bigint PRIMARY KEY,
		created_at timestamptz,
		updated_at timestamptz,
		employee_id_format text,
		id_card_format text,
		id_card_signing_key text,
		attendance_range_meters double precision,
		attendance_position public.geography(Point,4326),
		shift_duration bigint
	)`,
	`CREATE INDEX idx_hr_preferences_attendance_position ON hr_preferences USING gist (attendance_position)`,
}

func hrUp(ctx context.Context, tx pgx.Tx) error {
	for _, stmt := range hrStatements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func hrDown(ctx context.Context, tx pgx.Tx) error {
	stmts := []string{
		`DROP TABLE IF EXISTS hr_preferences`,
		`DROP TABLE IF EXISTS hr_rejected_overtimes`,
		`DROP TABLE IF EXISTS hr_approved_overtimes`,
		`DROP TABLE IF EXISTS hr_overtime_applications`,
		`DROP TABLE IF EXISTS hr_leave_evaluation_runs`,
		`DROP TABLE IF EXISTS hr_leave_attendance_uses`,
		`DROP TABLE IF EXISTS hr_leave_calc_preferences`,
		`DROP TABLE IF EXISTS hr_leave_journal`,
		`DROP TABLE IF EXISTS hr_rejected_leaves`,
		`DROP TABLE IF EXISTS hr_approved_leaves`,
		`DROP TABLE IF EXISTS hr_leave_applications`,
		`DROP TABLE IF EXISTS hr_attendances`,
		`DROP TABLE IF EXISTS hr_holidays`,
		`DROP TABLE IF EXISTS hr_ex_employees`,
		`DROP TABLE IF EXISTS hr_employees`,
		`DROP TABLE IF EXISTS hr_applicants`,
		`DROP TABLE IF EXISTS hr_job_forms`,
		`DROP TYPE IF EXISTS hr.hr_blood_group`,
	}
	for _, stmt := range stmts {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
