package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
)

func TestPlanPruneOrder(t *testing.T) {
	p := func(id int64) *int64 { return &id }

	// Tree:
	//   1 (root)
	//   ├── 2 (empty chain group -> should delete after 3, 4)
	//   │   └── 3 (group -> should delete after 4)
	//   │       └── 4 (leaf, unused, 0 bal -> delete first)
	//   ├── 5 (mixed group -> kept because 7 is referenced)
	//   │   ├── 6 (leaf, unused, 0 bal -> delete)
	//   │   └── 7 (leaf, referenced -> keep)
	//   ├── 8 (group -> kept because 9 has non-zero balance)
	//   │   └── 9 (leaf, non-zero bal -> keep)
	//   ├── 10 (group, directly referenced -> keep)
	//   │   └── 11 (leaf, unused, 0 bal -> delete)
	//   └── 12 (empty group, unused, 0 bal -> delete)
	//   13 (root, no children, unused, 0 bal -> delete)
	//   14 (root, only unused child 15 -> delete 15 then 14)
	accounts := []Account{
		{ID: 1, Code: 1000, Name: "Root", ParentID: nil},
		{ID: 2, Code: 1100, Name: "EmptyChain1", ParentID: p(1)},
		{ID: 3, Code: 1110, Name: "EmptyChain2", ParentID: p(2)},
		{ID: 4, Code: 1111, Name: "EmptyLeaf", ParentID: p(3)},
		{ID: 5, Code: 1200, Name: "Mixed", ParentID: p(1)},
		{ID: 6, Code: 1201, Name: "MixedUnused", ParentID: p(5)},
		{ID: 7, Code: 1202, Name: "MixedRef", ParentID: p(5)},
		{ID: 8, Code: 1300, Name: "NonZeroGroup", ParentID: p(1)},
		{ID: 9, Code: 1301, Name: "NonZeroLeaf", ParentID: p(8)},
		{ID: 10, Code: 1400, Name: "RefGroup", ParentID: p(1)},
		{ID: 11, Code: 1401, Name: "RefGroupUnusedChild", ParentID: p(10)},
		{ID: 12, Code: 1500, Name: "EmptyGroup", ParentID: p(1)},
		{ID: 13, Code: 2000, Name: "EmptyRoot", ParentID: nil},
		{ID: 14, Code: 3000, Name: "PrunableRoot", ParentID: nil},
		{ID: 15, Code: 3100, Name: "PrunableRootChild", ParentID: p(14)},
	}
	referenced := map[int64]bool{7: true, 10: true}
	nonZero := map[int64]bool{9: true}

	got := planPruneOrder(accounts, referenced, nonZero)
	var gotIDs []int64
	for _, a := range got {
		gotIDs = append(gotIDs, a.ID)
	}
	wantIDs := []int64{4, 3, 2, 6, 11, 12, 13, 15, 14}
	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Fatalf("planPruneOrder IDs = %v, want %v", gotIDs, wantIDs)
	}
}

func TestPlanPruneOrderCyclesSafe(t *testing.T) {
	p := func(id int64) *int64 { return &id }
	accounts := []Account{
		{ID: 10, Code: 100, Name: "A", ParentID: p(11)},
		{ID: 11, Code: 101, Name: "B", ParentID: p(10)},
	}
	got := planPruneOrder(accounts, nil, nil)
	if len(got) != 0 {
		t.Fatalf("expected cyclic accounts to be kept, got %+v", got)
	}
}

func TestAccountsPruneRouteGuards(t *testing.T) {
	app := newTestApp(t)
	for _, name := range []string{nameAccountsPrune, nameAccountsPruneSubmit} {
		method := http.MethodGet
		if name == nameAccountsPruneSubmit {
			method = http.MethodPost
		}
		target := routePath(app, name)
		h := routeHandler(t, app, name)

		req := httptest.NewRequest(method, target, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s unauthenticated status = %d, want 401", name, rec.Code)
		}

		req = httptest.NewRequest(method, target, nil)
		req.Header.Set("X-Test-User", "2:user:0")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s non-superuser status = %d, want 403", name, rec.Code)
		}
	}
}

func setupFinanceAccountsTestDB(t *testing.T) (*core.App, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("FINANCE_ACCOUNTS_TEST_DSN")
	if dsn == "" {
		t.Skipf("FINANCE_ACCOUNTS_TEST_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, stmt := range []string{
		`DROP SCHEMA IF EXISTS ext_ref_test CASCADE`,
		`DROP SCHEMA IF EXISTS finance_accounts CASCADE`,
		`DROP SCHEMA IF EXISTS users CASCADE`,
		`DROP SCHEMA IF EXISTS filesystem CASCADE`,
		`CREATE SCHEMA filesystem`,
		`CREATE TABLE filesystem.filesystem_nodes (id bigserial PRIMARY KEY)`,
		`CREATE SCHEMA users`,
		`CREATE TABLE users.users (id bigserial PRIMARY KEY)`,
		`CREATE SCHEMA finance_accounts`,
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
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL search_path TO finance_accounts, public`); err != nil {
		t.Fatalf("search_path: %v", err)
	}
	for _, pm := range *reg {
		if pm.Plugin != busNamespace {
			continue
		}
		for _, m := range pm.Migrations {
			if err := m.Up(ctx, tx); err != nil {
				t.Fatalf("migration %s up: %v", m.Name, err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	return app, pool
}

func TestAccountsPruneDB(t *testing.T) {
	app, pool := setupFinanceAccountsTestDB(t)
	ctx := context.Background()

	var rootID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM finance_accounts.accounts WHERE parent_id IS NULL ORDER BY code LIMIT 1`).Scan(&rootID); err != nil {
		t.Fatalf("load root account: %v", err)
	}

	insertAcct := func(name string, code int32, isGroup bool, parentID int64) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO finance_accounts.accounts (created_at, updated_at, name, code, is_group, balance_type, parent_id)
			VALUES (now(), now(), $1, $2, $3, 'Debit', $4) RETURNING id`,
			name, code, isGroup, parentID,
		).Scan(&id); err != nil {
			t.Fatalf("insert account %s: %v", name, err)
		}
		return id
	}

	var emptyRootID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO finance_accounts.accounts (created_at, updated_at, name, code, is_group, balance_type, parent_id)
		VALUES (now(), now(), 'Prune Empty Root', 99900, true, 'Debit', NULL) RETURNING id`).Scan(&emptyRootID); err != nil {
		t.Fatalf("insert empty root: %v", err)
	}
	emptyRootChildID := insertAcct("Prune Empty Root Child", 99901, false, emptyRootID)

	emptyGroupID := insertAcct("Prune Empty Group", 99100, true, rootID)
	emptyChildID := insertAcct("Prune Empty Child", 99101, false, emptyGroupID)
	keptGroupID := insertAcct("Prune Kept Group", 99200, true, rootID)
	journaledZeroID := insertAcct("Prune Journaled Zero", 99201, false, keptGroupID)
	templatedID := insertAcct("Prune Templated", 99202, false, keptGroupID)
	extRefID := insertAcct("Prune Ext Ref", 99203, false, keptGroupID)

	var currencyID, journalID, sourceDocID, entryID, tmplID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM finance_accounts.currencies LIMIT 1`).Scan(&currencyID); err != nil {
		t.Fatalf("load currency: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO finance_accounts.journals (created_at, updated_at, name, is_active, is_mutable, currency_id)
		VALUES (now(), now(), 'Test Journal', true, true, $1) RETURNING id`, currencyID).Scan(&journalID); err != nil {
		t.Fatalf("insert journal: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO finance_accounts.source_docs (created_at, updated_at, source_doc_type, source_doc_id)
		VALUES (now(), now(), 'test', 1) RETURNING id`).Scan(&sourceDocID); err != nil {
		t.Fatalf("insert source_doc: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO finance_accounts.journal_entries (created_at, updated_at, datetime, source_doc_id, journal_id)
		VALUES (now(), now(), now(), $1, $2) RETURNING id`, sourceDocID, journalID).Scan(&entryID); err != nil {
		t.Fatalf("insert journal_entry: %v", err)
	}
	for _, amt := range []string{"10.00", "-10.00"} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO finance_accounts.journal_entry_items (created_at, updated_at, datetime, account_id, amount, journal_entry_id)
			VALUES (now(), now(), now(), $1, $2, $3)`, journaledZeroID, amt, entryID); err != nil {
			t.Fatalf("insert journal_entry_item: %v", err)
		}
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO finance_accounts.custom_source_doc_templates (created_at, updated_at, name, variables)
		VALUES (now(), now(), 'Test Tmpl', '{}') RETURNING id`).Scan(&tmplID); err != nil {
		t.Fatalf("insert template: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO finance_accounts.custom_source_doc_journal_entry_item_templates (created_at, updated_at, custom_source_doc_template_id, account_id, formula)
		VALUES (now(), now(), $1, $2, '10')`, tmplID, templatedID); err != nil {
		t.Fatalf("insert template line: %v", err)
	}
	for _, stmt := range []string{
		`CREATE SCHEMA ext_ref_test`,
		`CREATE TABLE ext_ref_test.refs (id bigserial PRIMARY KEY, account_id bigint NOT NULL REFERENCES finance_accounts.accounts(id) ON DELETE RESTRICT)`,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("ext ref setup %q: %v", stmt, err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ext_ref_test.refs (account_id) VALUES ($1)`, extRefID); err != nil {
		t.Fatalf("insert ext ref: %v", err)
	}

	// List page displays the prune button.
	req := httptest.NewRequest(http.MethodGet, routePath(app, nameAccountsList), nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	rec := httptest.NewRecorder()
	routeHandler(t, app, nameAccountsList).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), routePath(app, nameAccountsPrune)) {
		t.Fatalf("accounts list missing prune button; status=%d", rec.Code)
	}

	// Preview form renders successfully.
	req = httptest.NewRequest(http.MethodGet, routePath(app, nameAccountsPrune), nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	rec = httptest.NewRecorder()
	routeHandler(t, app, nameAccountsPrune).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Prune Empty Child") {
		t.Fatalf("prune form missing preview; status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Submit deletes unused accounts depth-first and preserves referenced/root accounts.
	req = httptest.NewRequest(http.MethodPost, routePath(app, nameAccountsPruneSubmit), nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	rec = httptest.NewRecorder()
	routeHandler(t, app, nameAccountsPruneSubmit).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("prune submit status = %d, want 303; body=%s", rec.Code, rec.Body.String())
	}

	exists := func(id int64) bool {
		t.Helper()
		var ok bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finance_accounts.accounts WHERE id = $1)`, id).Scan(&ok); err != nil {
			t.Fatalf("exists(%d): %v", id, err)
		}
		return ok
	}
	for id, wantExists := range map[int64]bool{
		rootID:           true,
		emptyRootID:      false,
		emptyRootChildID: false,
		emptyGroupID:     false,
		emptyChildID:     false,
		keptGroupID:      true,
		journaledZeroID:  true,
		templatedID:      true,
		extRefID:         true,
	} {
		if got := exists(id); got != wantExists {
			t.Errorf("exists(%d) = %v, want %v", id, got, wantExists)
		}
	}
}
