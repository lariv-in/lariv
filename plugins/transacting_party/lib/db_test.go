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
	dsn := os.Getenv("TRANSACTING_PARTY_TEST_DSN")
	if dsn == "" {
		t.Skipf("TRANSACTING_PARTY_TEST_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS transacting party CASCADE`,
		`DROP SCHEMA IF EXISTS contacts CASCADE`,
		`DROP SCHEMA IF EXISTS companies CASCADE`,
		`CREATE SCHEMA companies`,
		`CREATE TABLE companies.companies (id bigserial PRIMARY KEY, name text NOT NULL)`,
		`INSERT INTO companies.companies (name) VALUES ('Acme Corp'), ('Beta LLC')`,
		`CREATE SCHEMA contacts`,
		`CREATE TABLE contacts.contacts (id bigserial PRIMARY KEY, name text NOT NULL)`,
		`INSERT INTO contacts.contacts (name) VALUES ('Ada Lovelace'), ('Grace Hopper')`,
		`CREATE SCHEMA transacting_party`,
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
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO transacting_party`); err != nil {
		t.Fatalf("search_path: %v", err)
	}
	for _, pm := range *reg {
		if pm.Plugin != "transacting_party" {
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

func TestTransactingPartyDBLifecycleSearchAndServices(t *testing.T) {
	app, _ := setupTestDB(t)
	ctx := context.Background()

	createFn, _ := app.GetItem[CreateTransactingPartyFunc]("transacting_party", "services", "create_transacting_party")
	updateFn, _ := app.GetItem[UpdateTransactingPartyFunc]("transacting_party", "services", "update_transacting_party")
	getFn, _ := app.GetItem[GetTransactingPartyFunc]("transacting_party", "services", "get_transacting_party")
	searchFn, _ := app.GetItem[SearchTransactingPartiesFunc]("transacting_party", "services", "search_transacting_parties")
	deleteFn, _ := app.GetItem[DeleteTransactingPartyFunc]("transacting_party", "services", "delete_transacting_party")
	reqFn, _ := app.GetItem[RequireExistingTransactingPartyFunc]("transacting_party", "services", "require_existing")
	dispFn, _ := app.GetItem[TransactingPartyDisplayNameFunc]("transacting_party", "services", "display_name")

	c1, err := createFn(ctx, TransactingPartyWrite{CompanyID: 1})
	if err != nil {
		t.Fatalf("create_transacting_party company: %v", err)
	}
	// Idempotent for same company.
	c1Again, err := createFn(ctx, TransactingPartyWrite{CompanyID: 1})
	if err != nil || c1Again != c1 {
		t.Fatalf("create_transacting_party idempotent = (%d, %v), want %d", c1Again, err, c1)
	}

	c2, err := createFn(ctx, TransactingPartyWrite{IndividualID: 1})
	if err != nil {
		t.Fatalf("create_transacting_party contact: %v", err)
	}

	if _, err := reqFn(ctx, c1); err != nil {
		t.Fatalf("require_existing: %v", err)
	}
	if name := dispFn(ctx, c1); name != "Acme Corp" {
		t.Errorf("display_name = %q, want Acme Corp", name)
	}

	got, err := getFn(ctx, c2)
	if err != nil || got.Name != "Ada Lovelace" || !got.IsIndividual {
		t.Fatalf("get_transacting_party = (%+v, %v)", got, err)
	}

	results, err := searchFn(ctx, "Ada", 10)
	if err != nil || len(results) != 1 || results[0].ID != c2 {
		t.Fatalf("search_transacting_parties = (%+v, %v)", results, err)
	}

	if _, err := updateFn(ctx, c2, TransactingPartyWrite{CompanyID: 1}); err == nil {
		t.Errorf("expected conflict error when updating c2 to already-claimed company 1")
	}

	if err := deleteFn(ctx, c2); err != nil {
		t.Fatalf("delete_transacting_party: %v", err)
	}
	if _, err := getFn(ctx, c2); err == nil {
		t.Errorf("expected error loading deleted transacting party")
	} else {
		if _, ok := errors.AsType[NotFoundError](err); !ok {
			t.Errorf("expected NotFoundError, got %T", err)
		}
	}
}

func TestTransactingPartyPickerAndCreateHTTPWithDB(t *testing.T) {
	app, _ := setupTestDB(t)

	form := url.Values{"company_id": {"1"}}
	postReq := httptest.NewRequest(http.MethodPost, "/dashboard/transacting-parties/create", strings.NewReader(form.Encode()))
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postReq.Header.Set("X-Test-User", "1:admin:1")
	postRec := httptest.NewRecorder()
	routeHandler(t, app, nameCreateSubmit).ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusSeeOther {
		t.Fatalf("POST create = %d, want 303; body=%s", postRec.Code, postRec.Body.String())
	}

	forForm := url.Values{"company_id": {"2"}}
	forReq := httptest.NewRequest(http.MethodPost, "/dashboard/transacting-parties/create?for=transacting_party_id", strings.NewReader(forForm.Encode()))
	forReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	forReq.Header.Set("X-Test-User", "1:admin:1")
	forRec := httptest.NewRecorder()
	routeHandler(t, app, nameCreateSubmit).ServeHTTP(forRec, forReq)
	if forRec.Code != http.StatusOK || !strings.Contains(forRec.Body.String(), `<lariv-fk-created`) || !strings.Contains(forRec.Body.String(), `for="transacting_party_id"`) {
		t.Fatalf("POST create from picker = %d, body=%s", forRec.Code, forRec.Body.String())
	}
	if forRec.Header().Get("Location") != "" {
		t.Fatalf("picker create redirected to %s", forRec.Header().Get("Location"))
	}

	pickReq := httptest.NewRequest(httplib.MethodQuery, "/dashboard/transacting-parties/pick?for=transacting_party_id", strings.NewReader("q=Acme"))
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
