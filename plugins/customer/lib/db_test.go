package lib

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func setupTestDB(t *testing.T) (*core.App, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("CUSTOMER_TEST_DSN")
	if dsn == "" {
		t.Skipf("CUSTOMER_TEST_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS customer CASCADE`,
		`DROP SCHEMA IF EXISTS contacts CASCADE`,
		`DROP SCHEMA IF EXISTS companies CASCADE`,
		`CREATE SCHEMA companies`,
		`CREATE TABLE companies.companies (id bigserial PRIMARY KEY, name text NOT NULL)`,
		`INSERT INTO companies.companies (name) VALUES ('Acme Corp'), ('Beta LLC')`,
		`CREATE SCHEMA contacts`,
		`CREATE TABLE contacts.contacts (id bigserial PRIMARY KEY, name text NOT NULL)`,
		`INSERT INTO contacts.contacts (name) VALUES ('Ada Lovelace'), ('Grace Hopper')`,
		`CREATE SCHEMA customer`,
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
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO customer`); err != nil {
		t.Fatalf("search_path: %v", err)
	}
	for _, pm := range *reg {
		if pm.Plugin != "customer" {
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

func TestCustomerDBLifecycleSearchAndServices(t *testing.T) {
	app, _ := setupTestDB(t)
	ctx := context.Background()

	createFn, _ := app.GetItem[CreateCustomerFunc]("customer", "services", "create_customer")
	updateFn, _ := app.GetItem[UpdateCustomerFunc]("customer", "services", "update_customer")
	getFn, _ := app.GetItem[GetCustomerFunc]("customer", "services", "get_customer")
	searchFn, _ := app.GetItem[SearchCustomersFunc]("customer", "services", "search_customers")
	deleteFn, _ := app.GetItem[DeleteCustomerFunc]("customer", "services", "delete_customer")
	reqFn, _ := app.GetItem[RequireExistingCustomerFunc]("customer", "services", "require_existing")
	dispFn, _ := app.GetItem[CustomerDisplayNameFunc]("customer", "services", "display_name")

	c1, err := createFn(ctx, CustomerWrite{CompanyID: 1})
	if err != nil {
		t.Fatalf("create_customer company: %v", err)
	}
	// Idempotent for same company.
	c1Again, err := createFn(ctx, CustomerWrite{CompanyID: 1})
	if err != nil || c1Again != c1 {
		t.Fatalf("create_customer idempotent = (%d, %v), want %d", c1Again, err, c1)
	}

	c2, err := createFn(ctx, CustomerWrite{IndividualID: 1})
	if err != nil {
		t.Fatalf("create_customer contact: %v", err)
	}

	if _, err := reqFn(ctx, c1); err != nil {
		t.Fatalf("require_existing: %v", err)
	}
	if name := dispFn(ctx, c1); name != "Acme Corp" {
		t.Errorf("display_name = %q, want Acme Corp", name)
	}

	got, err := getFn(ctx, c2)
	if err != nil || got.Name != "Ada Lovelace" || !got.IsIndividual {
		t.Fatalf("get_customer = (%+v, %v)", got, err)
	}

	results, err := searchFn(ctx, "Ada", 10)
	if err != nil || len(results) != 1 || results[0].ID != c2 {
		t.Fatalf("search_customers = (%+v, %v)", results, err)
	}

	if _, err := updateFn(ctx, c2, CustomerWrite{CompanyID: 1}); err == nil {
		t.Errorf("expected conflict error when updating c2 to already-claimed company 1")
	}

	if err := deleteFn(ctx, c2); err != nil {
		t.Fatalf("delete_customer: %v", err)
	}
	if _, err := getFn(ctx, c2); err == nil {
		t.Errorf("expected error loading deleted customer")
	} else {
		if _, ok := errors.AsType[NotFoundError](err); !ok {
			t.Errorf("expected NotFoundError, got %T", err)
		}
	}
}

func TestCustomerPickerAndCreateHTTPWithDB(t *testing.T) {
	app, _ := setupTestDB(t)

	form := url.Values{"company_id": {"1"}}
	postReq := httptest.NewRequest(http.MethodPost, "/dashboard/customers/create", strings.NewReader(form.Encode()))
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postReq.Header.Set("X-Test-User", "1:admin:1")
	postRec := httptest.NewRecorder()
	routeHandler(t, app, nameCreateSubmit).ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusSeeOther {
		t.Fatalf("POST create = %d, want 303; body=%s", postRec.Code, postRec.Body.String())
	}

	pickReq := httptest.NewRequest(httplib.MethodQuery, "/dashboard/customers/pick?for=customer_id", strings.NewReader("q=Acme"))
	pickReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	pickReq.Header.Set("X-Test-User", "1:admin:1")
	pickRec := httptest.NewRecorder()
	routeHandler(t, app, nameSelectQuery).ServeHTTP(pickRec, pickReq)
	if pickRec.Code != http.StatusOK {
		t.Fatalf("QUERY pick = %d", pickRec.Code)
	}
	if !strings.Contains(pickRec.Body.String(), "Acme Corp") {
		t.Errorf("expected Acme Corp in picker response:\n%s", pickRec.Body.String())
	}
}
