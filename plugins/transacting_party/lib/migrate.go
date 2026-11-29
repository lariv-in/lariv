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
	registry.Add("transacting_party", migration.Migration{
		Name:    "create_customers",
		Version: 1,
		Up:      createTransactingPartiesUp,
		Down:    createTransactingPartiesDown,
	})
	return nil
}

func createTransactingPartiesUp(ctx context.Context, tx pgx.Tx) error {
	// pgx Exec uses the extended protocol and rejects multiple statements in one call.
	// search_path during Up is only the transacting party schema, so companies.* and contacts.* are qualified.
	statements := []string{
		`CREATE TABLE transacting_parties (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			is_individual boolean NOT NULL,
			company_id bigint REFERENCES companies.companies(id) ON DELETE RESTRICT ON UPDATE CASCADE,
			individual_id bigint REFERENCES contacts.contacts(id) ON DELETE RESTRICT ON UPDATE CASCADE,
			CONSTRAINT ck_transacting_parties_party CHECK (
				(is_individual AND individual_id IS NOT NULL AND company_id IS NULL)
				OR (NOT is_individual AND company_id IS NOT NULL AND individual_id IS NULL)
			)
		)`,
		`CREATE UNIQUE INDEX ux_transacting_parties_company ON transacting_parties (company_id) WHERE NOT is_individual`,
		`CREATE UNIQUE INDEX ux_transacting_parties_individual ON transacting_parties (individual_id) WHERE is_individual`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createTransactingPartiesDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS transacting_parties CASCADE`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
