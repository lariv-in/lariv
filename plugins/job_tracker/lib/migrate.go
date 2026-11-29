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
	registry.Add("job_tracker", migration.Migration{
		Name:    "create_job_tracker",
		Version: 1,
		Up:      createJobTrackerUp,
		Down:    createJobTrackerDown,
	})
	return nil
}

// documentJobColumns are finance header tables that gain a nullable job_id.
// search_path during Up is only job_tracker, so every name is schema-qualified.
var documentJobColumns = []string{
	"finance_invoices.quotation_invoices",
	"finance_invoices.draft_invoices",
	"finance_invoices.posted_invoices",
	"finance_invoices.cancelled_invoices",
	"finance_purchases.draft_purchases",
	"finance_purchases.posted_purchases",
	"finance_purchases.cancelled_purchases",
	"finance_payments.payments",
}

func createJobTrackerUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE TABLE jobs (
			id bigserial PRIMARY KEY,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz,
			name text NOT NULL,
			created_by_id bigint NOT NULL REFERENCES users.users(id) ON DELETE RESTRICT ON UPDATE CASCADE,
			remarks text,
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON DELETE RESTRICT ON UPDATE CASCADE
		)`,
		`CREATE INDEX idx_job_tracker_jobs_transacting_party_id ON jobs (transacting_party_id)`,
		`CREATE INDEX idx_job_tracker_jobs_created_by_id ON jobs (created_by_id)`,
		`CREATE TABLE job_logs (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			job_id bigint NOT NULL REFERENCES jobs(id) ON DELETE CASCADE ON UPDATE CASCADE,
			created_by_id bigint NOT NULL REFERENCES users.users(id) ON DELETE RESTRICT ON UPDATE CASCADE,
			datetime timestamptz NOT NULL,
			description text NOT NULL
		)`,
		`CREATE INDEX idx_job_tracker_job_logs_job_id ON job_logs (job_id)`,
	}
	for _, table := range documentJobColumns {
		statements = append(statements,
			`ALTER TABLE `+table+` ADD COLUMN job_id bigint REFERENCES job_tracker.jobs(id) ON DELETE SET NULL ON UPDATE CASCADE`,
			`CREATE INDEX idx_`+indexSuffix(table)+`_job_id ON `+table+` (job_id)`,
		)
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createJobTrackerDown(ctx context.Context, tx pgx.Tx) error {
	statements := make([]string, 0, len(documentJobColumns)*2+2)
	for i := len(documentJobColumns) - 1; i >= 0; i-- {
		table := documentJobColumns[i]
		statements = append(statements, `ALTER TABLE `+table+` DROP COLUMN IF EXISTS job_id`)
	}
	statements = append(statements,
		`DROP TABLE IF EXISTS job_logs CASCADE`,
		`DROP TABLE IF EXISTS jobs CASCADE`,
	)
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func indexSuffix(qualified string) string {
	out := make([]byte, 0, len(qualified))
	for i := 0; i < len(qualified); i++ {
		switch qualified[i] {
		case '.':
			out = append(out, '_')
		default:
			out = append(out, qualified[i])
		}
	}
	return string(out)
}
