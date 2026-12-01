package lib

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func setupTestDB(t *testing.T) (*core.App, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("COMPANIES_TEST_DSN")
	if dsn == "" {
		t.Skipf("COMPANIES_TEST_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS companies CASCADE`,
		`DROP SCHEMA IF EXISTS users CASCADE`,
		`DROP SCHEMA IF EXISTS filesystem CASCADE`,
		`DROP SCHEMA IF EXISTS bank_accounts CASCADE`,
		`CREATE SCHEMA filesystem`,
		`CREATE TABLE filesystem.filesystem_nodes (id bigserial PRIMARY KEY)`,
		`CREATE SCHEMA bank_accounts`,
		`CREATE TABLE bank_accounts.bank_accounts (id bigserial PRIMARY KEY)`,
		`CREATE SCHEMA users`,
		`CREATE TABLE users.users (id bigserial PRIMARY KEY, name text NOT NULL, email text UNIQUE)`,
		`INSERT INTO users.users (name, email) VALUES ('Ada', 'ada@example.com'), ('Grace', 'grace@example.com')`,
		`CREATE SCHEMA companies`,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("setup sql %q: %v", stmt, err)
		}
	}

	app := newTestApp(t)
	app.SetItem(pool, "db", "pg")
	reg, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok {
		t.Fatal("migrations registry missing")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO companies`); err != nil {
		t.Fatalf("search_path: %v", err)
	}
	for _, pm := range *reg {
		if pm.Plugin != "companies" {
			continue
		}
		for _, m := range pm.Migrations {
			if err := m.Up(ctx, tx); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatalf("migration Up: %v", err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	return app, pool
}

func TestCompanyDBLifecycleAndVisibility(t *testing.T) {
	app, pool := setupTestDB(t)
	ctx := context.Background()
	model, err := Model(app)
	if err != nil {
		t.Fatalf("Model: %v", err)
	}

	city := "Bengaluru"
	state := "29"
	c, err := createCompany(ctx, pool, CompanyWrite{Name: "Acme Corp", City: &city, State: &state})
	if err != nil {
		t.Fatalf("createCompany: %v", err)
	}

	// Companies are not scoped per user: every list sees every company.
	if _, total, err := listCompanies(ctx, pool, model, "name:Acme", "", 1, 25, nil); err != nil || total != 1 {
		t.Fatalf("list = (%d, %v), want 1", total, err)
	}
	if _, total, err := listCompanies(ctx, pool, model, "", "", 1, 25, nil); err != nil || total != 1 {
		t.Fatalf("list all = (%d, %v), want 1", total, err)
	}
	if _, found, err := findCompany(ctx, pool, c.ID); err != nil || !found {
		t.Fatalf("findCompany = (%v, %v), want found", found, err)
	}

	if err := deleteCompany(ctx, pool, c.ID); err != nil {
		t.Fatalf("deleteCompany: %v", err)
	}
}
