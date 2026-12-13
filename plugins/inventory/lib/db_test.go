package lib

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func TestPostgresCreatesStockAndInMovement(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("INVENTORY_TEST_DSN"))
	if dsn == "" {
		t.Skip("INVENTORY_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS inventory CASCADE`,
		`DROP SCHEMA IF EXISTS customer CASCADE`,
		`DROP SCHEMA IF EXISTS contacts CASCADE`,
		`DROP SCHEMA IF EXISTS filesystem CASCADE`,
		`DROP SCHEMA IF EXISTS users CASCADE`,
		`CREATE SCHEMA transacting_party`,
		`CREATE TABLE transacting_party.transacting_parties (id bigserial PRIMARY KEY)`,
		`CREATE SCHEMA contacts`,
		`CREATE TABLE contacts.contacts (id bigserial PRIMARY KEY)`,
		`CREATE SCHEMA filesystem`,
		`CREATE TABLE filesystem.filesystem_nodes (id bigserial PRIMARY KEY)`,
		`CREATE SCHEMA users`,
		`CREATE TABLE users.users (id bigserial PRIMARY KEY)`,
		`CREATE SCHEMA inventory`,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}

	app := &core.App{}
	app.SetItem(&migration.Registry{}, "migrations")
	if err := installMigration(app); err != nil {
		t.Fatal(err)
	}
	reg, _ := app.GetItem[*migration.Registry]("migrations")
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO inventory, public`); err != nil {
		t.Fatal(err)
	}
	for _, pluginMig := range *reg {
		if pluginMig.Plugin != busNamespace {
			continue
		}
		for _, m := range pluginMig.Migrations {
			if err := m.Up(ctx, tx); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatalf("Up: %v", err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	var customerID int64
	if err := pool.QueryRow(ctx, `INSERT INTO transacting_party.transacting_parties DEFAULT VALUES RETURNING id`).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	stockID, err := createStock(ctx, pool, "Cement", "quantity", "")
	if err != nil {
		t.Fatal(err)
	}
	qty, err := formula.ParseDecimal("3")
	if err != nil {
		t.Fatal(err)
	}
	movementID, err := createIn(ctx, pool, partyInput{
		Datetime:           time.Date(2026, 4, 2, 9, 0, 0, 0, time.UTC),
		TransactingPartyID: customerID,
		References:         [][2]string{{"PO", "123"}},
		Lines:              []LineInput{{StockID: stockID, Qty: qty, QtyType: "quantity"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var number string
	if err := pool.QueryRow(ctx, `SELECT number FROM inventory.inventory_stock_movements_in WHERE id = $1`, movementID).Scan(&number); err != nil {
		t.Fatal(err)
	}
	if number != "SM-2026-1" {
		t.Fatalf("number = %q", number)
	}
}
