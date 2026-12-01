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
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func openTestPool(t *testing.T) (*core.App, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("BANK_ACCOUNTS_TEST_DSN")
	if dsn == "" {
		t.Skip("BANK_ACCOUNTS_TEST_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, `DROP SCHEMA IF EXISTS bank_accounts CASCADE; CREATE SCHEMA bank_accounts`); err != nil {
		t.Fatalf("recreate schema: %v", err)
	}

	app := newTestApp(t)
	app.SetItem(pool, "db", "pg")
	reg, ok := app.GetItem[*migration.Registry]("migrations")
	if !ok || reg == nil {
		t.Fatal("migrations registry missing")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO bank_accounts`); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("search_path: %v", err)
	}
	for _, pm := range *reg {
		if pm.Plugin != "bank_accounts" {
			continue
		}
		for _, m := range pm.Migrations {
			if err := m.Up(ctx, tx); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatalf("migration %s Up: %v", m.Name, err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	return app, pool
}

func TestBankAccountsDBCRUDAndSearch(t *testing.T) {
	app, pool := openTestPool(t)
	ctx := context.Background()

	if err := upsertBanks(ctx, pool, []Bank{{
		BankName:   strPtr("HDFC Bank"),
		BankCode:   "HDFC",
		IFSC:       "HDFC0001234",
		BranchName: strPtr("Andheri"),
		City:       strPtr("MUMBAI"),
	}}); err != nil {
		t.Fatalf("upsertBanks: %v", err)
	}

	// The IFSC is matched case-insensitively and the bank is resolved from it.
	acct, err := createBankAccount(ctx, pool, BankAccountWrite{
		Name:          "Operating",
		AccountNumber: "1234567890",
		IfscCode:      " hdfc0001234 ",
	})
	if err != nil {
		t.Fatalf("createBankAccount: %v", err)
	}
	if acct.ID <= 0 || acct.Name != "Operating" {
		t.Fatalf("unexpected account: %+v", acct)
	}
	if acct.IfscCode != "HDFC0001234" || acct.BankName != "HDFC Bank" || acct.BranchName != "Andheri" {
		t.Fatalf("bank not resolved from IFSC: %+v", acct)
	}

	// Unknown IFSC and missing IFSC fail with ValidationError.
	for _, ifsc := range []string{"ZZZZ0000000", ""} {
		_, err = createBankAccount(ctx, pool, BankAccountWrite{Name: "Bad", AccountNumber: "1", IfscCode: ifsc})
		if _, ok := errors.AsType[ValidationError](err); !ok {
			t.Fatalf("expected ValidationError for IFSC %q, got %v", ifsc, err)
		}
	}

	// Missing name should fail with ValidationError.
	_, err = createBankAccount(ctx, pool, BankAccountWrite{
		Name:          "",
		AccountNumber: "999",
		IfscCode:      "HDFC0001234",
	})
	if _, ok := errors.AsType[ValidationError](err); !ok {
		t.Fatalf("expected ValidationError for empty name, got %v", err)
	}

	model, err := BankAccountModel(app)
	if err != nil {
		t.Fatalf("BankAccountModel: %v", err)
	}
	rows, total, err := listBankAccounts(ctx, pool, model, "name:Operating", "Name", 1, 25, nil)
	if err != nil {
		t.Fatalf("listBankAccounts: %v", err)
	}
	if total != 1 || len(rows) != 1 || rows[0].AccountNumber != "1234567890" {
		t.Fatalf("unexpected list result: total=%d rows=%+v", total, rows)
	}
	if rows[0].BankName != "HDFC Bank" {
		t.Fatalf("list should join the bank name, got %+v", rows[0])
	}

	// IFSC searches by case-insensitive substring, with no trigram index on it.
	rows, total, err = listBankAccounts(ctx, pool, model, "ifsc_code:hdfc00", "Name", 1, 25, nil)
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("ifsc substring search: total=%d rows=%+v err=%v", total, rows, err)
	}
	var trgm int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM pg_indexes WHERE schemaname = 'bank_accounts' AND indexdef ILIKE '%gin_trgm_ops%' AND indexdef ILIKE '%(ifsc%'`).Scan(&trgm); err != nil || trgm != 0 {
		t.Fatalf("expected no trigram index on ifsc, got %d (err %v)", trgm, err)
	}

	// Lucene traverses the bank relation.
	rows, total, err = listBankAccounts(ctx, pool, model, "bank.bank_name:\"HDFC Bank\"", "Bank", 1, 25, nil)
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("search through bank relation: total=%d rows=%+v err=%v", total, rows, err)
	}

	// Verify POST /dashboard/bank-accounts/create with empty account_number returns 422 without double <lariv-modal>.
	h := resolveRoute(t, app, nameCreateSubmit)
	form := url.Values{}
	form.Set("name", "Test")
	form.Set("account_number", "")
	req := httptest.NewRequest(http.MethodPost, httplib.PartialPath("/dashboard/bank-accounts/create"), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:"+usersLib.RoleAdmin+":0")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "<lariv-modal>") {
		t.Fatalf("422 POST must not wrap in <lariv-modal>")
	}
}

func strPtr(s string) *string { return &s }

func TestBankPickerListsDirectory(t *testing.T) {
	app, pool := openTestPool(t)
	ctx := context.Background()
	if err := upsertBanks(ctx, pool, []Bank{
		{BankName: strPtr("HDFC Bank"), BankCode: "HDFC", IFSC: "HDFC0001234", BranchName: strPtr("Andheri")},
		{BankName: strPtr("State Bank of India"), BankCode: "SBIN", IFSC: "SBIN0000001", BranchName: strPtr("Main")},
	}); err != nil {
		t.Fatalf("upsertBanks: %v", err)
	}
	h := resolveRoute(t, app, nameBankSelect+"_partial")
	req := httptest.NewRequest(http.MethodGet, httplib.PartialPath("/dashboard/bank-accounts/banks/pick")+"?for=bank_account_ifsc&q=bank_name:HDFC*", nil)
	req.Header.Set("X-Test-User", "1:"+usersLib.RoleAdmin+":0")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `value="HDFC0001234"`) || strings.Contains(body, "SBIN0000001") {
		t.Fatalf("picker should list only matching banks:\n%s", body)
	}
}
