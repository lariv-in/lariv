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
	registry.Add("addresses", migration.Migration{
		Name:    "create_pin_codes",
		Version: 1,
		Up:      createPinCodesUp,
		Down:    createPinCodesDown,
	})
	registry.Add("addresses", migration.Migration{
		Name:    "create_addresses",
		Version: 2,
		Up:      createAddressesUp,
		Down:    createAddressesDown,
	})
	return nil
}

func execAll(ctx context.Context, tx pgx.Tx, statements []string) error {
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createPinCodesUp(ctx context.Context, tx pgx.Tx) error {
	// pgx Exec uses the extended protocol and rejects multiple statements in one call.
	// search_path during Up is only the addresses schema, so public.* is qualified.
	return execAll(ctx, tx, []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TABLE IF NOT EXISTS pin_codes (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			pincode text COLLATE "C" NOT NULL,
			office_name text COLLATE "C",
			office_type text COLLATE "C",
			delivery text COLLATE "C",
			district text COLLATE "C",
			state_name text COLLATE "C",
			circle_name text COLLATE "C",
			region_name text COLLATE "C",
			division_name text COLLATE "C",
			latitude double precision,
			longitude double precision,
			CONSTRAINT pin_codes_pincode_key UNIQUE (pincode)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_pin_codes_district_trgm ON pin_codes USING gin (district public.gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_pin_codes_state_name_trgm ON pin_codes USING gin (state_name public.gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_pin_codes_office_name_trgm ON pin_codes USING gin (office_name public.gin_trgm_ops)`,
	})
}

func createPinCodesDown(ctx context.Context, tx pgx.Tx) error {
	return execAll(ctx, tx, []string{
		`DROP TABLE IF EXISTS pin_codes`,
	})
}

func createAddressesUp(ctx context.Context, tx pgx.Tx) error {
	return execAll(ctx, tx, []string{
		`CREATE TABLE IF NOT EXISTS addresses (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			label text COLLATE "C" NOT NULL,
			line_1 text COLLATE "C" NOT NULL,
			line_2 text COLLATE "C",
			landmark text COLLATE "C",
			city text COLLATE "C",
			pincode text COLLATE "C" REFERENCES pin_codes (pincode) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_addresses_label_trgm ON addresses USING gin (label public.gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_addresses_line_1_trgm ON addresses USING gin (line_1 public.gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_addresses_city_trgm ON addresses USING gin (city public.gin_trgm_ops)`,
		`CREATE INDEX IF NOT EXISTS idx_addresses_pincode ON addresses (pincode)`,
	})
}

func createAddressesDown(ctx context.Context, tx pgx.Tx) error {
	return execAll(ctx, tx, []string{
		`DROP TABLE IF EXISTS addresses`,
	})
}
