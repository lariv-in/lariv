package lib

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

// installMigration registers schema migrations v1 (create_inventory) and
// v2 (inventory_references_jsonb) under the "inventory" namespace.
func installMigration(app *core.App) error {
	registry, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || registry == nil {
		return errors.New("migrations not found in the app bus; is lariv.migration installed?")
	}
	registry.Add(busNamespace, migration.Migration{
		Name:    "create_inventory",
		Version: 1,
		Up:      createInventoryUp,
		Down:    createInventoryDown,
	})
	registry.Add(busNamespace, migration.Migration{
		Name:    "inventory_references_jsonb",
		Version: 2,
		Up:      inventoryReferencesJSONBUp,
		Down:    inventoryReferencesJSONBDown,
	})
	return nil
}

func inventoryReferencesJSONBUp(ctx context.Context, tx pgx.Tx) error {
	for _, table := range []string{"inventory_stock_movements_in", "inventory_stock_movements_out"} {
		statements := []string{
			`ALTER TABLE ` + table + ` ADD COLUMN IF NOT EXISTS "references" jsonb NOT NULL DEFAULT '[]'::jsonb`,
			`UPDATE ` + table + ` SET "references" = "references" || jsonb_build_array(jsonb_build_array('E-Way Bill No.', BTRIM(eway_bill))) WHERE NULLIF(BTRIM(eway_bill), '') IS NOT NULL`,
			`ALTER TABLE ` + table + ` DROP COLUMN IF EXISTS eway_bill`,
		}
		for _, stmt := range statements {
			if _, err := tx.Exec(ctx, stmt); err != nil {
				return err
			}
		}
	}
	statements := []string{
		`ALTER TABLE inventory_stock_movements_process ADD COLUMN IF NOT EXISTS "references" jsonb NOT NULL DEFAULT '[]'::jsonb`,
		`ALTER TABLE inventory_preferences ADD COLUMN IF NOT EXISTS default_references jsonb NOT NULL DEFAULT '[]'::jsonb`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func inventoryReferencesJSONBDown(ctx context.Context, tx pgx.Tx) error {
	for _, table := range []string{"inventory_stock_movements_in", "inventory_stock_movements_out"} {
		statements := []string{
			`ALTER TABLE ` + table + ` ADD COLUMN IF NOT EXISTS eway_bill text`,
			`UPDATE ` + table + ` SET eway_bill = NULLIF((SELECT elem->>1 FROM jsonb_array_elements("references") elem WHERE elem->>0 = 'E-Way Bill No.' LIMIT 1), '') WHERE jsonb_typeof("references") = 'array'`,
			`ALTER TABLE ` + table + ` DROP COLUMN IF EXISTS "references"`,
		}
		for _, stmt := range statements {
			if _, err := tx.Exec(ctx, stmt); err != nil {
				return err
			}
		}
	}
	statements := []string{
		`ALTER TABLE inventory_stock_movements_process DROP COLUMN IF EXISTS "references"`,
		`ALTER TABLE inventory_preferences DROP COLUMN IF EXISTS default_references`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createInventoryUp(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public`,
		`CREATE TABLE inventory_stocks (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			name text NOT NULL,
			qty_type varchar(32) NOT NULL,
			qty_unit text NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE inventory_stock_movements_in (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			datetime timestamptz NOT NULL,
			vehicle_out_datetime timestamptz,
			number text NOT NULL,
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			vehicle_type text,
			vehicle_number text,
			eway_bill text,
			driver_id bigint REFERENCES contacts.contacts(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			delivery_challan bigint REFERENCES filesystem.filesystem_nodes(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			created_by_id bigint REFERENCES users.users(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE INDEX idx_inventory_movements_in_customer ON inventory_stock_movements_in (transacting_party_id)`,
		`CREATE INDEX idx_inventory_movements_in_datetime ON inventory_stock_movements_in (datetime)`,
		`CREATE TABLE inventory_stock_movements_out (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			datetime timestamptz NOT NULL,
			vehicle_out_datetime timestamptz,
			number text NOT NULL,
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			vehicle_type text,
			vehicle_number text,
			eway_bill text,
			driver_id bigint REFERENCES contacts.contacts(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			created_by_id bigint REFERENCES users.users(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE INDEX idx_inventory_movements_out_customer ON inventory_stock_movements_out (transacting_party_id)`,
		`CREATE INDEX idx_inventory_movements_out_datetime ON inventory_stock_movements_out (datetime)`,
		`CREATE TABLE inventory_stock_movements_process (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			datetime timestamptz NOT NULL,
			number text NOT NULL,
			transacting_party_id bigint NOT NULL REFERENCES transacting_party.transacting_parties(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			created_by_id bigint REFERENCES users.users(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE INDEX idx_inventory_movements_process_customer ON inventory_stock_movements_process (transacting_party_id)`,
		`CREATE TABLE inventory_stock_movement_in_lines (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			stock_id bigint NOT NULL REFERENCES inventory_stocks(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			movement_id bigint NOT NULL REFERENCES inventory_stock_movements_in(id) ON UPDATE CASCADE ON DELETE CASCADE,
			qty numeric(19,6) NOT NULL,
			qty_unit text NOT NULL,
			qty_type varchar(32) NOT NULL
		)`,
		`CREATE INDEX idx_inventory_in_lines_stock ON inventory_stock_movement_in_lines (stock_id)`,
		`CREATE INDEX idx_inventory_in_lines_movement ON inventory_stock_movement_in_lines (movement_id)`,
		`CREATE TABLE inventory_stock_movement_out_lines (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			stock_id bigint NOT NULL REFERENCES inventory_stocks(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			movement_id bigint NOT NULL REFERENCES inventory_stock_movements_out(id) ON UPDATE CASCADE ON DELETE CASCADE,
			qty numeric(19,6) NOT NULL,
			qty_unit text NOT NULL,
			qty_type varchar(32) NOT NULL
		)`,
		`CREATE INDEX idx_inventory_out_lines_stock ON inventory_stock_movement_out_lines (stock_id)`,
		`CREATE INDEX idx_inventory_out_lines_movement ON inventory_stock_movement_out_lines (movement_id)`,
		`CREATE TABLE inventory_stock_movement_process_lines (
			id bigserial PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			stock_id bigint NOT NULL REFERENCES inventory_stocks(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			movement_id bigint NOT NULL REFERENCES inventory_stock_movements_process(id) ON UPDATE CASCADE ON DELETE CASCADE,
			qty numeric(19,6) NOT NULL,
			qty_unit text NOT NULL,
			qty_type varchar(32) NOT NULL,
			side varchar(16) NOT NULL
		)`,
		`CREATE INDEX idx_inventory_process_lines_stock ON inventory_stock_movement_process_lines (stock_id)`,
		`CREATE INDEX idx_inventory_process_lines_movement ON inventory_stock_movement_process_lines (movement_id)`,
		`CREATE TABLE inventory_stock_movement_out_ins (
			out_id bigint NOT NULL REFERENCES inventory_stock_movements_out(id) ON UPDATE CASCADE ON DELETE CASCADE,
			in_id bigint NOT NULL REFERENCES inventory_stock_movements_in(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (out_id, in_id)
		)`,
		`CREATE TABLE inventory_stock_movement_out_processes (
			out_id bigint NOT NULL REFERENCES inventory_stock_movements_out(id) ON UPDATE CASCADE ON DELETE CASCADE,
			process_id bigint NOT NULL REFERENCES inventory_stock_movements_process(id) ON UPDATE CASCADE ON DELETE RESTRICT,
			PRIMARY KEY (out_id, process_id)
		)`,
		`CREATE TABLE inventory_preferences (
			id bigint PRIMARY KEY,
			created_at timestamptz,
			updated_at timestamptz,
			movement_number_format text,
			company_name text,
			company_address text,
			company_phone text,
			company_email text,
			company_gstin text,
			terms_and_conditions text,
			logo_vnode_id bigint,
			signature_vnode_id bigint,
			movement_in_template text,
			movement_out_template text
		)`,
		`INSERT INTO inventory_preferences (id, movement_number_format)
			SELECT 1, 'SM-{{YYYY}}-{{SEQ}}'
			WHERE NOT EXISTS (SELECT 1 FROM inventory_preferences WHERE id = 1)`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func createInventoryDown(ctx context.Context, tx pgx.Tx) error {
	statements := []string{
		`DROP TABLE IF EXISTS inventory_stock_movement_out_processes`,
		`DROP TABLE IF EXISTS inventory_stock_movement_out_ins`,
		`DROP TABLE IF EXISTS inventory_stock_movement_process_lines`,
		`DROP TABLE IF EXISTS inventory_stock_movement_out_lines`,
		`DROP TABLE IF EXISTS inventory_stock_movement_in_lines`,
		`DROP TABLE IF EXISTS inventory_stock_movements_process`,
		`DROP TABLE IF EXISTS inventory_stock_movements_out`,
		`DROP TABLE IF EXISTS inventory_stock_movements_in`,
		`DROP TABLE IF EXISTS inventory_preferences`,
		`DROP TABLE IF EXISTS inventory_stocks`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
