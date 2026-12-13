package lib

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func setupTestDB(t *testing.T) (*core.App, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("CONTACTS_TEST_DSN")
	if dsn == "" {
		t.Skipf("CONTACTS_TEST_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS contacts CASCADE`,
		`DROP SCHEMA IF EXISTS companies CASCADE`,
		`CREATE SCHEMA companies`,
		`CREATE TABLE companies.companies (id bigserial PRIMARY KEY, name text NOT NULL)`,
		`INSERT INTO companies.companies (name) VALUES ('Acme Corp')`,
		`CREATE SCHEMA contacts`,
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
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO contacts`); err != nil {
		t.Fatalf("search_path: %v", err)
	}
	for _, pm := range *reg {
		if pm.Plugin != "contacts" {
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

func TestContactDBLifecycleSearchAndServices(t *testing.T) {
	app, pool := setupTestDB(t)
	ctx := context.Background()
	model, err := Model(app)
	if err != nil {
		t.Fatalf("Model: %v", err)
	}

	createFn, _ := app.GetItem[CreateContactFunc]("contacts", "services", "create_contact")
	updateFn, _ := app.GetItem[UpdateContactFunc]("contacts", "services", "update_contact")
	getFn, _ := app.GetItem[GetContactFunc]("contacts", "services", "get_contact")
	searchFn, _ := app.GetItem[SearchContactsFunc]("contacts", "services", "search_contacts")
	deleteFn, _ := app.GetItem[DeleteContactFunc]("contacts", "services", "delete_contact")

	companyID := int64(1)
	email := "ada@example.com"
	phone := pgdb.PhoneNumber("9876543210")
	created, err := createFn(ctx, ContactWrite{
		CompanyID: &companyID,
		Name:      "Ada Lovelace",
		Email:     &email,
		Phone:     &phone,
		IsPrimary: true,
	})
	if err != nil {
		t.Fatalf("create_contact: %v", err)
	}

	got, err := getFn(ctx, created.ID)
	if err != nil || got.Name != "Ada Lovelace" || got.CompanyID == nil || *got.CompanyID != 1 {
		t.Fatalf("get_contact = (%+v, %v)", got, err)
	}

	rows, total, err := listContacts(ctx, pool, model, "name:Ada", "Company", 1, 25, nil)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].CompanyName != "Acme Corp" {
		t.Fatalf("listContacts = (%+v, total=%d, err=%v)", rows, total, err)
	}

	found, err := searchFn(ctx, "987654", 10)
	if err != nil || len(found) != 1 || found[0].ID != created.ID {
		t.Fatalf("search_contacts = (%+v, %v)", found, err)
	}

	updatedName := "Ada King"
	if _, err := updateFn(ctx, created.ID, ContactWrite{
		CompanyID: nil,
		Name:      updatedName,
		Email:     &email,
		Phone:     &phone,
		IsPrimary: false,
	}); err != nil {
		t.Fatalf("update_contact: %v", err)
	}

	if err := deleteFn(ctx, created.ID); err != nil {
		t.Fatalf("delete_contact: %v", err)
	}
	if _, err := getFn(ctx, created.ID); err == nil {
		t.Fatal("expected NotFoundError after delete")
	} else {
		if _, ok := errors.AsType[NotFoundError](err); !ok {
			t.Fatalf("expected NotFoundError, got %T: %v", err, err)
		}
	}
}
