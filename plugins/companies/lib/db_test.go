package lib

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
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

func TestCompanyDBLifecycleAndScoping(t *testing.T) {
	app, pool := setupTestDB(t)
	ctx := context.Background()
	model, err := Model(app)
	if err != nil {
		t.Fatalf("Model: %v", err)
	}

	city := "Bengaluru"
	state := "29"
	c, err := createCompany(ctx, pool, CompanyWrite{Name: "Acme Corp", City: &city, State: &state}, 1)
	if err != nil {
		t.Fatalf("createCompany: %v", err)
	}

	// Owner sees company, non-member does not, superuser sees all.
	ada := usersLib.Actor{UserID: 1, Role: "admin", Superuser: false}
	grace := usersLib.Actor{UserID: 2, Role: "admin", Superuser: false}
	root := usersLib.Actor{UserID: 99, Role: "superuser", Superuser: true}

	if _, total, err := listCompanies(ctx, pool, model, ada, "name:Acme", "", 1, 25, nil); err != nil || total != 1 {
		t.Fatalf("ada list = (%d, %v), want 1", total, err)
	}
	if _, total, err := listCompanies(ctx, pool, model, grace, "", "", 1, 25, nil); err != nil || total != 0 {
		t.Fatalf("grace list = (%d, %v), want 0", total, err)
	}
	if _, total, err := listCompanies(ctx, pool, model, root, "", "", 1, 25, nil); err != nil || total != 1 {
		t.Fatalf("root list = (%d, %v), want 1", total, err)
	}

	if err := setActiveCompany(ctx, pool, 1, &c.ID); err != nil {
		t.Fatalf("setActiveCompany: %v", err)
	}
	active, err := activeCompanyForUser(ctx, pool, 1)
	if err != nil || active == nil || *active != c.ID {
		t.Fatalf("activeCompanyForUser = (%v, %v), want %d", active, err, c.ID)
	}

	if err := deleteCompany(ctx, pool, c.ID); err != nil {
		t.Fatalf("deleteCompany: %v", err)
	}
}
