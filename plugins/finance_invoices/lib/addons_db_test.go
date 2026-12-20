package lib

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// setupInvoiceAddonsDB rebuilds the schemas the hub, form and load_invoice_rows tests touch in
// the database named by FINANCE_INVOICES_TEST_DSN. It drops finance_invoices, finance_products,
// finance_taxes, finance_payments and bank_accounts first, so point the DSN at a throwaway
// database only. Tables carry the columns the plugin reads and writes, without foreign keys.
func setupInvoiceAddonsDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("FINANCE_INVOICES_TEST_DSN")
	if dsn == "" {
		t.Skip("FINANCE_INVOICES_TEST_DSN not set; skipping Postgres integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	stmts := []string{
		`DROP SCHEMA IF EXISTS finance_invoices CASCADE`,
		`DROP SCHEMA IF EXISTS finance_products CASCADE`,
		`DROP SCHEMA IF EXISTS finance_taxes CASCADE`,
		`DROP SCHEMA IF EXISTS finance_payments CASCADE`,
		`DROP SCHEMA IF EXISTS bank_accounts CASCADE`,
		`CREATE SCHEMA finance_invoices`,
		`CREATE SCHEMA finance_taxes`,
		`CREATE SCHEMA finance_payments`,
		`CREATE SCHEMA bank_accounts`,
		`CREATE TABLE finance_taxes.taxes (id bigserial PRIMARY KEY, name text NOT NULL DEFAULT '', percentage numeric(19,6) NOT NULL DEFAULT 0, tax_type text NOT NULL DEFAULT 'levied')`,
		`CREATE TABLE finance_payments.payments (id bigserial PRIMARY KEY, number text NOT NULL DEFAULT '', amount numeric(19,6) NOT NULL, datetime timestamptz NOT NULL)`,
		`CREATE TABLE bank_accounts.bank_accounts (id bigserial PRIMARY KEY, name text, account_number text, ifsc_code text)`,
		`CREATE TABLE bank_accounts.banks (ifsc text PRIMARY KEY, bank_name text)`,
		`CREATE TABLE finance_invoices.test_sites (id bigserial PRIMARY KEY, invoice_id bigint NOT NULL, name text NOT NULL)`,
		`CREATE TYPE finance_invoices.invoice_status AS ENUM ('Not Sent', 'Sent', 'Partially Paid', 'Paid')`,
	}
	common := `number text, status finance_invoices.invoice_status NOT NULL DEFAULT 'Not Sent', "references" jsonb NOT NULL DEFAULT '[]'::jsonb, payment_reference text, bank_account_id bigint, remarks text,
		datetime timestamptz NOT NULL, delivery_date date, transacting_party_id bigint NOT NULL`
	stmts = append(stmts,
		`CREATE TABLE finance_invoices.draft_invoices (id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz, `+common+`, draft_payment_term_id bigint)`,
		`CREATE TABLE finance_invoices.posted_invoices (id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz, posted_at timestamptz, `+common+`, journal_id bigint NOT NULL DEFAULT 0, journal_entry_id bigint NOT NULL DEFAULT 0, posted_payment_term_id bigint)`,
		`CREATE TABLE finance_invoices.cancelled_invoices (id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz, posted_invoice_id bigint NOT NULL UNIQUE, posted_at timestamptz, cancelled_at timestamptz, `+common+`, credit_note_id bigint NOT NULL DEFAULT 0, journal_id bigint NOT NULL DEFAULT 0, posted_payment_term_id bigint)`,
		`CREATE TABLE finance_invoices.partially_paid_invoices (id bigserial PRIMARY KEY, payment_id bigint NOT NULL UNIQUE, posted_invoice_id bigint NOT NULL)`,
		`CREATE TABLE finance_invoices.paid_invoices (id bigserial PRIMARY KEY, payment_id bigint NOT NULL UNIQUE, posted_invoice_id bigint NOT NULL UNIQUE)`,
		`CREATE TABLE finance_invoices.invoice_paid_amounts (id bigserial PRIMARY KEY, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), posted_invoice_id bigint NOT NULL REFERENCES finance_invoices.posted_invoices(id) ON UPDATE CASCADE ON DELETE CASCADE, payment_id bigint NOT NULL REFERENCES finance_payments.payments(id) ON UPDATE CASCADE ON DELETE RESTRICT, amount numeric(19,6) NOT NULL CHECK (amount > 0))`,
	)
	for _, k := range []struct{ prefix, fk string }{{"draft", "draft_invoice_id"}, {"posted", "posted_invoice_id"}, {"cancelled", "cancelled_invoice_id"}} {
		stmts = append(stmts,
			`CREATE TABLE finance_invoices.`+k.prefix+`_invoice_lines (
				id bigserial PRIMARY KEY, created_at timestamptz, updated_at timestamptz, `+k.fk+` bigint NOT NULL,
				product_id bigint, product_name text NOT NULL, product_remarks text, hsn_code bigint,
				variable_types text NOT NULL DEFAULT '{}', sales_price_formula text NOT NULL DEFAULT '',
				rate numeric(19,6) NOT NULL, quantity numeric(19,6) NOT NULL,
				qty_kind text NOT NULL DEFAULT 'quantity', qty_unit text NOT NULL DEFAULT 'Number',
				variable_values text NOT NULL DEFAULT '{}', pre_tax_amount numeric(19,6) NOT NULL DEFAULT 0, remarks text)`,
			`CREATE TABLE finance_invoices.`+k.prefix+`_invoice_taxes (`+k.fk+` bigint NOT NULL, tax_id bigint NOT NULL, PRIMARY KEY (`+k.fk+`, tax_id))`,
			`CREATE TABLE finance_invoices.`+k.prefix+`_invoice_line_taxes (`+k.prefix+`_invoice_line_id bigint NOT NULL, tax_id bigint NOT NULL, PRIMARY KEY (`+k.prefix+`_invoice_line_id, tax_id))`,
		)
	}
	for _, stmt := range stmts {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("setup %q: %v", stmt, err)
		}
	}
	return pool
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

// newInvoiceHandlerApp is a fully installed app (routes, fragments, stub guards) on pool.
func newInvoiceHandlerApp(t *testing.T, pool *pgxpool.Pool) (*core.App, map[string]core.AppGetter[httplib.Route]) {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_accounts", "preferences_addons")
	app.SetItem(&map[string]any{}, "finance_accounts", "source_docs")
	app.SetItem(&map[string]any{}, "finance_transacting_parties", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_transacting_parties", "journal_sections")
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	webcomponents.SeedTopbarButtons(app)
	_ = webcomponents.RegisterEmbedded(app)
	_ = webcomponents.RegisterRoutes(app)
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	_ = codemirror.RegisterComponents(app)
	_ = codemirror.SeedDefaultLanguages(app)
	_ = httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("")
	}))
	SeedExtensions(app)
	app.SetItem(pool, "db", "pg")
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app, routes
}

func serveRoute(t *testing.T, app *core.App, routes map[string]core.AppGetter[httplib.Route], name, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	key, _ := httplib.Key(app, routeOwner, name)
	getter, ok := routes[key]
	if !ok {
		t.Fatalf("route %s not registered", name)
	}
	rt, err := getter(app)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if m := regexp.MustCompile(`/i/(\d+)/`).FindStringSubmatch(target); m != nil {
		req.SetPathValue("id", m[1])
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("X-Test-User", "1:admin:1")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	rec := httptest.NewRecorder()
	rt.Handler.ServeHTTP(rec, req)
	return rec
}

func seedDraft(t *testing.T, pool *pgxpool.Pool, number string) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `INSERT INTO finance_invoices.draft_invoices (created_at, updated_at, number, datetime, transacting_party_id) VALUES (now(), now(), $1, '2026-01-02T10:00:00Z', 7) RETURNING id`, number).Scan(&id); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `INSERT INTO finance_invoices.draft_invoice_lines (draft_invoice_id, product_name, rate, quantity, pre_tax_amount) VALUES ($1, 'Item', 10, 1, 10)`, id)
	return id
}

const sitesExpression = `(SELECT string_agg(s.name, ', ' ORDER BY s.name) FROM finance_invoices.test_sites s WHERE s.invoice_id = "finance_invoices"."draft_invoices"."id")`

func sitesHubAddon(calls *int) HubAddon {
	return HubAddon{
		Key:   "sites",
		Title: "Sites",
		Order: 5,
		Cells: func(ctx context.Context, pool *pgxpool.Pool, kind DetailKind, ids []int64) (map[int64]string, error) {
			*calls++
			out := map[int64]string{}
			rows, err := pool.Query(ctx, `SELECT invoice_id, string_agg(name, ', ' ORDER BY name) FROM finance_invoices.test_sites WHERE invoice_id = ANY($1) GROUP BY invoice_id`, ids)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			for rows.Next() {
				var id int64
				var names string
				if err := rows.Scan(&id, &names); err != nil {
					return nil, err
				}
				out[id] = names
			}
			return out, rows.Err()
		},
		SearchField: func(kind DetailKind) *pgdb.Field[string] {
			if kind != KindDraft {
				return nil
			}
			return &pgdb.Field[string]{Column: "sites", Expression: sitesExpression, SubstringSearch: true}
		},
	}
}

func TestHubAddonColumnCellAndEnabledColumns(t *testing.T) {
	pool := setupInvoiceAddonsDB(t)
	app, routes := newInvoiceHandlerApp(t, pool)
	d1 := seedDraft(t, pool, "D-ONE")
	d2 := seedDraft(t, pool, "D-TWO")
	mustExec(t, pool, `INSERT INTO finance_invoices.test_sites (invoice_id, name) VALUES ($1, 'Foo Tower'), ($1, 'Annex'), ($2, 'Bar Plaza')`, d1, d2)

	list := routePath(app, nameDraftsList)

	// Nothing registered: no extra column.
	rec := serveRoute(t, app, routes, nameDraftsList, http.MethodGet, list, "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "Sites") || strings.Contains(rec.Body.String(), `data-column="sites"`) {
		t.Fatalf("baseline status=%d unexpectedly lists addon: %s", rec.Code, rec.Body.String())
	}
	baseline := rec.Body.String()

	calls := 0
	app.SetItem(sitesHubAddon(&calls), "finance_invoices", "hub_addons", "sites")

	// Default columns are number,transacting_party,date,total; addon column is listed in the picker
	// but disabled by default (so Cells is skipped until enabled).
	rec = serveRoute(t, app, routes, nameDraftsList, http.MethodGet, list, "")
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, body)
	}
	if calls != 0 {
		t.Fatalf("Cells called %d times, want 0 when addon is disabled by default", calls)
	}
	for _, want := range []string{
		`default-columns="number,transacting_party,date,total"`,
		`data-column="sites"`, // listed in the enabled-columns control
	} {
		if !strings.Contains(body, want) {
			t.Errorf("hub lacks %q\n%s", want, body)
		}
	}
	if strings.Contains(body, "<span>Sites</span>") || strings.Contains(body, "Annex, Foo Tower") {
		t.Fatalf("disabled-by-default addon column rendered: %s", body)
	}
	if strings.Contains(baseline, "Sites") {
		t.Fatal("baseline polluted")
	}

	// Enabled-columns persistence: a columns parameter without "sites" hides the column and skips Cells;
	// one with it enables the column and calls Cells once per page.
	calls = 0
	rec = serveRoute(t, app, routes, nameDraftsList, http.MethodGet, list+"?columns=number,total", "")
	body = rec.Body.String()
	if strings.Contains(body, "<span>Sites</span>") || strings.Contains(body, "Annex, Foo Tower") {
		t.Fatalf("disabled addon column rendered: %s", body)
	}
	if !strings.Contains(body, `data-column="sites"`) || calls != 0 {
		t.Fatalf("disabled addon must stay in the picker and skip Cells (calls=%d)", calls)
	}
	calls = 0
	rec = serveRoute(t, app, routes, nameDraftsList, http.MethodGet, list+"?columns=number,sites", "")
	body = rec.Body.String()
	if !strings.Contains(body, "<span>Sites</span>") || !strings.Contains(body, "<span>Annex, Foo Tower</span>") || calls != 1 {
		t.Fatalf("enabled addon column missing (calls=%d): %s", calls, body)
	}
	if !strings.Contains(body, "columns=number%2Csites") && !strings.Contains(body, "columns=number,sites") {
		t.Fatalf("sort/pagination links drop the columns parameter: %s", body)
	}
}

func TestHubAddonSearchFieldFiltersHub(t *testing.T) {
	pool := setupInvoiceAddonsDB(t)
	app, routes := newInvoiceHandlerApp(t, pool)
	d1 := seedDraft(t, pool, "D-ONE")
	d2 := seedDraft(t, pool, "D-TWO")
	mustExec(t, pool, `INSERT INTO finance_invoices.test_sites (invoice_id, name) VALUES ($1, 'Foo Tower'), ($2, 'Bar Plaza')`, d1, d2)

	calls := 0
	app.SetItem(sitesHubAddon(&calls), "finance_invoices", "hub_addons", "sites")

	if schema := invoiceSearchSchema(app, "drafts"); !strings.Contains(schema, `"sites"`) {
		t.Fatalf("draft schema lacks sites: %s", schema)
	}
	if schema := invoiceSearchSchema(app, "posted"); strings.Contains(schema, `"sites"`) {
		t.Fatalf("posted schema must not list sites (SearchField returned nil): %s", schema)
	}
	if m, ok := app.GetItem[*pgdb.Model]("models", "finance_invoices", "draft"); !ok || m == nil {
		t.Fatal("registered draft model missing")
	} else if _, has := m.Field("sites"); has {
		t.Fatal("registered draft model was mutated")
	}

	list := routePath(app, nameDraftsList)
	// A bare wildcard and a quoted term both match (SubstringSearch); a quoted * is literal.
	for _, q := range []string{`sites:Foo*`, `sites:"Foo"`, `sites:foo`} {
		rec := serveRoute(t, app, routes, nameDraftsList, http.MethodGet, list+"?q="+url.QueryEscape(q), "")
		body := rec.Body.String()
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", q, rec.Code, body)
		}
		if !strings.Contains(body, "D-ONE") || strings.Contains(body, "D-TWO") {
			t.Fatalf("%s did not filter to D-ONE: %s", q, body)
		}
	}
}

// The registered drafts hub is unchanged when no addon is registered.
func TestHubViewWithoutAddonsHasNoExtras(t *testing.T) {
	pool := setupInvoiceAddonsDB(t)
	app, _ := newInvoiceHandlerApp(t, pool)
	seedDraft(t, pool, "D-ONE")
	view, err := invoiceHubView(context.Background(), app, url.Values{}, KindDraft, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.ExtraColumns) != 0 || len(view.Columns) != 10 || len(view.Rows) != 1 || view.Rows[0].Extra != nil {
		t.Fatalf("view = %d extra, %d columns, rows %+v", len(view.ExtraColumns), len(view.Columns), view.Rows)
	}
}

func stubFormAddon(onSave func(ctx context.Context, tx pgx.Tx, draftID int64, v url.Values) error) FormAddon {
	return FormAddon{
		Key:   "sites",
		Order: 1,
		Render: func(ctx context.Context, app *core.App, draftID int64) (templ.Component, error) {
			return templ.Raw(`<input name="site" data-draft="` + itoa64(draftID) + `">`), nil
		},
		Save: onSave,
	}
}

func itoa64(n int64) string { return strconv.FormatInt(n, 10) }

func createBody(extra string) string {
	v := url.Values{}
	v.Set("transacting_party_id", "7")
	v.Set("datetime", "2026-01-02T10:00:00Z")
	v.Set("lines", `[{"product_name":"Consulting","rate":100,"quantity":2}]`)
	return v.Encode() + extra
}

func countRows(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestFormAddonCreateRenderSaveAndRollback(t *testing.T) {
	pool := setupInvoiceAddonsDB(t)
	app, routes := newInvoiceHandlerApp(t, pool)
	create := routePath(app, nameDraftCreateSub)

	// No addon registered: the form has no addon area and creating works as before.
	rec := serveRoute(t, app, routes, nameDraftCreate, http.MethodGet, routePath(app, nameDraftCreate), "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `data-slot="addons"`) {
		t.Fatalf("baseline create form status=%d: %s", rec.Code, rec.Body.String())
	}
	rec = serveRoute(t, app, routes, nameDraftCreateSub, http.MethodPost, create, createBody(""))
	if rec.Code != http.StatusSeeOther || countRows(t, pool, "finance_invoices.draft_invoices") != 1 {
		t.Fatalf("baseline create status=%d body=%s", rec.Code, rec.Body.String())
	}

	var savedFor int64
	var savedSite string
	app.SetItem(stubFormAddon(func(ctx context.Context, tx pgx.Tx, draftID int64, v url.Values) error {
		savedFor, savedSite = draftID, v.Get("site")
		_, err := tx.Exec(ctx, `INSERT INTO finance_invoices.test_sites (invoice_id, name) VALUES ($1, $2)`, draftID, v.Get("site"))
		return err
	}), "finance_invoices", "form_addons", "sites")

	// Create form renders the addon with draft id 0, below the lines editor.
	rec = serveRoute(t, app, routes, nameDraftCreate, http.MethodGet, routePath(app, nameDraftCreate), "")
	body := rec.Body.String()
	if !strings.Contains(body, `data-draft="0"`) || !strings.Contains(body, `data-slot="addons"`) ||
		strings.Index(body, "lariv-input-invoice-lines") > strings.Index(body, `data-slot="addons"`) {
		t.Fatalf("create form addon area missing or misplaced: %s", body)
	}

	rec = serveRoute(t, app, routes, nameDraftCreateSub, http.MethodPost, create, createBody("&site=Foo+Tower"))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create with addon status=%d body=%s", rec.Code, rec.Body.String())
	}
	var siteName string
	var siteInvoice int64
	if err := pool.QueryRow(context.Background(), `SELECT invoice_id, name FROM finance_invoices.test_sites`).Scan(&siteInvoice, &siteName); err != nil {
		t.Fatalf("addon row: %v", err)
	}
	if siteName != "Foo Tower" || siteInvoice != savedFor || savedSite != "Foo Tower" || siteInvoice <= 1 {
		t.Fatalf("addon row = (%d, %q), Save saw (%d, %q)", siteInvoice, siteName, savedFor, savedSite)
	}

	// A failing Save is a 422 with the real error, no double modal, and the draft is rolled back.
	app.SetItem(stubFormAddon(func(ctx context.Context, tx pgx.Tx, draftID int64, v url.Values) error {
		return errors.New("site name is already taken")
	}), "finance_invoices", "form_addons", "sites")
	drafts, sites := countRows(t, pool, "finance_invoices.draft_invoices"), countRows(t, pool, "finance_invoices.test_sites")
	rec = serveRoute(t, app, routes, nameDraftCreateSub, http.MethodPost, create, createBody("&site=Dup"))
	body = rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "site name is already taken") || strings.Contains(body, "<lariv-modal>") {
		t.Fatalf("failed Save status=%d body=%s", rec.Code, body)
	}
	if !strings.Contains(body, `data-draft="0"`) {
		t.Fatalf("re-rendered form lost the addon area: %s", body)
	}
	if countRows(t, pool, "finance_invoices.draft_invoices") != drafts || countRows(t, pool, "finance_invoices.test_sites") != sites {
		t.Fatal("failed Save left rows behind")
	}
}

func TestDraftEditFormFillsLineTaxes(t *testing.T) {
	pool := setupInvoiceAddonsDB(t)
	app, routes := newInvoiceHandlerApp(t, pool)
	mustExec(t, pool, `INSERT INTO finance_taxes.taxes (id, name, percentage, tax_type) VALUES (3, 'GST', 18, 'levied'), (4, 'Cess', 1, 'levied')`)
	id := seedDraft(t, pool, "D-TAX")
	var lineID int64
	if err := pool.QueryRow(context.Background(), `SELECT id FROM finance_invoices.draft_invoice_lines WHERE draft_invoice_id = $1`, id).Scan(&lineID); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `INSERT INTO finance_invoices.draft_invoice_line_taxes (draft_invoice_line_id, tax_id) VALUES ($1, 3), ($1, 4)`, lineID)

	edit := routePath(app, nameDraftEdit, "id", itoa64(id))
	rec := serveRoute(t, app, routes, nameDraftEdit, http.MethodGet, edit, "")
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, body)
	}
	for _, want := range []string{`&quot;tax_ids&quot;:[3,4]`, "GST (18%)", "Cess (1%)", `&quot;percentage&quot;:&quot;18&quot;`, `&quot;tax_type&quot;:&quot;levied&quot;`} {
		if !strings.Contains(body, want) {
			t.Fatalf("edit form missing %q:\n%s", want, body)
		}
	}
}

func TestFormAddonEditRenderSaveAndRollback(t *testing.T) {
	pool := setupInvoiceAddonsDB(t)
	app, routes := newInvoiceHandlerApp(t, pool)
	id := seedDraft(t, pool, "D-ONE")
	edit := routePath(app, nameDraftEdit, "id", itoa64(id))
	editSub := routePath(app, nameDraftEditSub, "id", itoa64(id))

	rec := serveRoute(t, app, routes, nameDraftEdit, http.MethodGet, edit, "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `data-slot="addons"`) {
		t.Fatalf("baseline edit form status=%d: %s", rec.Code, rec.Body.String())
	}

	var savedFor int64
	app.SetItem(stubFormAddon(func(ctx context.Context, tx pgx.Tx, draftID int64, v url.Values) error {
		savedFor = draftID
		_, err := tx.Exec(ctx, `INSERT INTO finance_invoices.test_sites (invoice_id, name) VALUES ($1, $2)`, draftID, v.Get("site"))
		return err
	}), "finance_invoices", "form_addons", "sites")

	rec = serveRoute(t, app, routes, nameDraftEdit, http.MethodGet, edit, "")
	if !strings.Contains(rec.Body.String(), `data-draft="`+itoa64(id)+`"`) {
		t.Fatalf("edit form addon not rendered with draft id: %s", rec.Body.String())
	}
	rec = serveRoute(t, app, routes, nameDraftEditSub, http.MethodPost, editSub, createBody("&site=Edited"))
	if rec.Code != http.StatusSeeOther || savedFor != id || countRows(t, pool, "finance_invoices.test_sites") != 1 {
		t.Fatalf("edit status=%d savedFor=%d body=%s", rec.Code, savedFor, rec.Body.String())
	}

	app.SetItem(stubFormAddon(func(ctx context.Context, tx pgx.Tx, draftID int64, v url.Values) error {
		return errors.New("cannot save site")
	}), "finance_invoices", "form_addons", "sites")
	var before string
	_ = pool.QueryRow(context.Background(), `SELECT COALESCE(remarks, '') FROM finance_invoices.draft_invoices WHERE id = $1`, id).Scan(&before)
	rec = serveRoute(t, app, routes, nameDraftEditSub, http.MethodPost, editSub, createBody("&remarks=changed"))
	body := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "cannot save site") || strings.Contains(body, "<lariv-modal>") {
		t.Fatalf("failed edit Save status=%d body=%s", rec.Code, body)
	}
	var after string
	_ = pool.QueryRow(context.Background(), `SELECT COALESCE(remarks, '') FROM finance_invoices.draft_invoices WHERE id = $1`, id).Scan(&after)
	if after != before {
		t.Fatalf("failed Save kept the draft update: %q -> %q", before, after)
	}
}

func TestLoadInvoiceRowsStates(t *testing.T) {
	pool := setupInvoiceAddonsDB(t)
	ctx := context.Background()
	mustExec(t, pool, `INSERT INTO finance_taxes.taxes (id, name, percentage, tax_type) VALUES (1, 'GST', 10, 'levied')`)

	// Draft 1: lines 100 (product 5) + 50 (no product), a 10% line tax on the first: 150 + 10.
	mustExec(t, pool, `INSERT INTO finance_invoices.draft_invoices (id, number, datetime, delivery_date, transacting_party_id) VALUES (1, NULL, '2026-01-02T10:00:00Z', '2026-02-01', 7)`)
	mustExec(t, pool, `INSERT INTO finance_invoices.draft_invoice_lines (id, draft_invoice_id, product_id, product_name, rate, quantity, pre_tax_amount) VALUES (1, 1, 5, 'A', 100, 1, 100), (2, 1, NULL, 'B', 50, 1, 50)`)
	mustExec(t, pool, `INSERT INTO finance_invoices.draft_invoice_line_taxes (draft_invoice_line_id, tax_id) VALUES (1, 1)`)

	// Posted 1: plain, 200 with a 10% header tax: 220.
	// Posted 2: partial, 100, payment of 40.  Posted 3: paid, 100.  Posted 4: cancelled (cancelled doc 80).
	for i := 1; i <= 4; i++ {
		mustExec(t, pool, `INSERT INTO finance_invoices.posted_invoices (id, number, datetime, transacting_party_id) VALUES ($1::bigint, 'INV/'||$1::bigint::text, '2026-01-03T10:00:00Z', 8)`, i)
	}
	mustExec(t, pool, `INSERT INTO finance_invoices.posted_invoice_lines (posted_invoice_id, product_id, product_name, rate, quantity, pre_tax_amount) VALUES (1, 6, 'P', 200, 1, 200), (2, 7, 'P', 100, 1, 100), (3, 7, 'P', 100, 1, 100), (4, 7, 'P', 80, 1, 80)`)
	mustExec(t, pool, `INSERT INTO finance_invoices.posted_invoice_taxes (posted_invoice_id, tax_id) VALUES (1, 1)`)
	mustExec(t, pool, `INSERT INTO finance_payments.payments (id, amount, datetime) VALUES (1, 40, '2026-01-10T09:00:00Z'), (2, 100, '2026-01-11T09:00:00Z'), (3, 30, '2026-01-12T09:00:00Z')`)
	mustExec(t, pool, `INSERT INTO finance_invoices.partially_paid_invoices (id, payment_id, posted_invoice_id) VALUES (11, 1, 2), (12, 3, 2)`)
	mustExec(t, pool, `UPDATE finance_invoices.posted_invoices SET status = 'Paid' WHERE id = 3`)
	mustExec(t, pool, `INSERT INTO finance_invoices.cancelled_invoices (id, posted_invoice_id, number, datetime, delivery_date, transacting_party_id) VALUES (31, 4, 'CN/4', '2026-01-04T10:00:00Z', '2026-03-01', 9)`)
	mustExec(t, pool, `INSERT INTO finance_invoices.cancelled_invoice_lines (cancelled_invoice_id, product_id, product_name, rate, quantity, pre_tax_amount) VALUES (31, 9, 'C', 80, 1, 80)`)

	app := &core.App{}
	SeedExtensions(app)
	installServices(app)
	load, ok := app.GetItem[LoadInvoiceRowsFunc]("finance_invoices", "services", "load_invoice_rows")
	if !ok || load == nil {
		t.Fatal("finance_invoices.services.load_invoice_rows missing or wrong type")
	}

	refs := []InvoiceRef{
		{KindPosted, 3}, {KindDraft, 1}, {KindDraft, 999}, {KindPosted, 1}, {KindPosted, 4}, {KindPosted, 2}, {KindPosted, 999},
	}
	rows, err := load(ctx, pool, refs)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	wantRefs := []InvoiceRef{{KindPosted, 3}, {KindDraft, 1}, {KindPosted, 1}, {KindPosted, 4}, {KindPosted, 2}}
	if len(rows) != len(wantRefs) {
		t.Fatalf("got %d rows, want %d: %+v", len(rows), len(wantRefs), rows)
	}
	for i, r := range rows {
		if r.Ref != wantRefs[i] {
			t.Fatalf("row %d ref = %+v, want %+v (input order, missing skipped)", i, r.Ref, wantRefs[i])
		}
		if r.FinalDueDate != nil {
			t.Fatalf("row %d FinalDueDate = %v, want nil", i, r.FinalDueDate)
		}
	}
	dec := func(d formula.Decimal) string { return d.FormatFixed(2) }
	ptr := func(p *int64) int64 {
		if p == nil {
			return -1
		}
		return *p
	}

	paid, draft, posted, cancelled, partial := rows[0], rows[1], rows[2], rows[3], rows[4]

	if draft.Status != "Draft" || draft.Number != "#1" || dec(draft.Untaxed) != "150.00" || dec(draft.Tax) != "10.00" || dec(draft.Total) != "160.00" ||
		dec(draft.OpenBalance) != "0.00" || draft.TransactingPartyID != 7 || draft.DeliveryDate == nil || draft.DeliveryDate.Format("2006-01-02") != "2026-02-01" ||
		len(draft.ProductIDs) != 1 || draft.ProductIDs[0] != 5 || draft.PaymentDatetime != nil {
		t.Errorf("draft row = %+v", draft)
	}
	if posted.Status != "Posted" || posted.Number != "INV/1" || dec(posted.Untaxed) != "200.00" || dec(posted.Tax) != "20.00" || dec(posted.Total) != "220.00" ||
		dec(posted.OpenBalance) != "220.00" || posted.PaymentDatetime != nil || posted.CancelledID != nil || posted.PaidID != nil || posted.PartialID != nil ||
		len(posted.ProductIDs) != 1 || posted.ProductIDs[0] != 6 || posted.DeliveryDate != nil {
		t.Errorf("posted row = %+v", posted)
	}
	if partial.Status != "Partial" || dec(partial.Total) != "100.00" || dec(partial.OpenBalance) != "30.00" || ptr(partial.PartialID) != 12 || partial.PaidID != nil ||
		partial.PaymentDatetime == nil || !partial.PaymentDatetime.Equal(time.Date(2026, 1, 12, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("partial row = %+v", partial)
	}
	if paid.Status != "Paid" || dec(paid.Total) != "100.00" || dec(paid.OpenBalance) != "0.00" || paid.PaidID != nil || paid.PartialID != nil {
		t.Errorf("paid row = %+v", paid)
	}
	if cancelled.Status != "Cancelled" || cancelled.Number != "CN/4" || dec(cancelled.Total) != "80.00" || dec(cancelled.OpenBalance) != "0.00" ||
		ptr(cancelled.CancelledID) != 31 || cancelled.TransactingPartyID != 9 || cancelled.Ref.Kind != KindPosted || cancelled.Ref.ID != 4 ||
		len(cancelled.ProductIDs) != 1 || cancelled.ProductIDs[0] != 9 || cancelled.DeliveryDate == nil {
		t.Errorf("cancelled row = %+v", cancelled)
	}

	if rows, err := load(ctx, pool, nil); err != nil || len(rows) != 0 {
		t.Errorf("no refs: rows=%v err=%v", rows, err)
	}
	if _, err := load(ctx, pool, []InvoiceRef{{KindQuotation, 1}}); err == nil {
		t.Error("quotation ref must be rejected")
	}
}

func TestPartiallyPaidStatusAndPaidAmountsDB(t *testing.T) {
	pool := setupInvoiceAddonsDB(t)
	ctx := context.Background()

	mustExec(t, pool, `INSERT INTO finance_invoices.posted_invoices (id, number, datetime, transacting_party_id) VALUES (10, 'INV/10', '2026-01-03T10:00:00Z', 5)`)
	mustExec(t, pool, `INSERT INTO finance_invoices.posted_invoice_lines (posted_invoice_id, product_id, product_name, rate, quantity, pre_tax_amount) VALUES (10, 1, 'Item', 100, 1, 100)`)
	mustExec(t, pool, `INSERT INTO finance_payments.payments (id, number, amount, datetime) VALUES (50, 'PAY/50', 999, '2026-01-05T10:00:00Z')`)

	// Missing payment_id must fail.
	if _, err := createInvoicePaidAmount(ctx, pool, 10, 0, formula.DecimalFromInt(20)); err == nil {
		t.Fatal("expected error for missing payment_id")
	}
	// Create partial paid amount linked to payment 50 (whose own amount is 999).
	amt, err := formula.ParseDecimal("25.50")
	if err != nil {
		t.Fatalf("ParseDecimal: %v", err)
	}
	rowID, err := createInvoicePaidAmount(ctx, pool, 10, 50, amt)
	if err != nil {
		t.Fatalf("createInvoicePaidAmount: %v", err)
	}
	rows, err := loadInvoiceRows(ctx, pool, []InvoiceRef{{KindPosted, 10}})
	if err != nil || len(rows) != 1 {
		t.Fatalf("loadInvoiceRows = (%+v, %v)", rows, err)
	}
	if rows[0].Status != InvoiceStatusPartial || rows[0].OpenBalance.FormatFixed(2) != "74.50" {
		t.Fatalf("got status=%q open=%s, want Partial / 74.50", rows[0].Status, rows[0].OpenBalance.FormatFixed(2))
	}

	// Update amount to equal total -> auto-syncs to Paid.
	if err := updateInvoicePaidAmount(ctx, pool, 10, rowID, 50, formula.DecimalFromInt(100)); err != nil {
		t.Fatalf("updateInvoicePaidAmount(100): %v", err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status::text FROM finance_invoices.posted_invoices WHERE id = 10`).Scan(&status); err != nil {
		t.Fatalf("query status: %v", err)
	}
	if status != StatusPaid {
		t.Fatalf("status after full amount = %q, want %q", status, StatusPaid)
	}

	// Update amount back below total -> auto-syncs to Partially Paid.
	if err := updateInvoicePaidAmount(ctx, pool, 10, rowID, 50, formula.DecimalFromInt(40)); err != nil {
		t.Fatalf("updateInvoicePaidAmount(40): %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT status::text FROM finance_invoices.posted_invoices WHERE id = 10`).Scan(&status); err != nil {
		t.Fatalf("query status: %v", err)
	}
	if status != StatusPartiallyPaid {
		t.Fatalf("status after partial amount = %q, want %q", status, StatusPartiallyPaid)
	}

	// Manual transition away from Partially Paid preserves invoice_paid_amounts rows.
	if err := transitionPostedInvoiceStatusTx(ctx, pool, 10, StatusSent); err != nil {
		t.Fatalf("transitionPostedInvoiceStatusTx(Sent): %v", err)
	}
	var ipaCount int
	if err := pool.QueryRow(ctx, `SELECT status::text FROM finance_invoices.posted_invoices WHERE id = 10`).Scan(&status); err != nil {
		t.Fatalf("query status: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM finance_invoices.invoice_paid_amounts WHERE posted_invoice_id = 10`).Scan(&ipaCount); err != nil {
		t.Fatalf("query ipa count: %v", err)
	}
	if status != StatusSent || ipaCount != 1 {
		t.Fatalf("after manual transition away: status=%q ipaCount=%d, want Sent / 1", status, ipaCount)
	}

	// Deleting the referenced payment must be restricted.
	if _, err := pool.Exec(ctx, `DELETE FROM finance_payments.payments WHERE id = 50`); err == nil {
		t.Fatal("expected FK RESTRICT error deleting linked payment")
	}

	// Delete the link row -> auto-syncs to Sent and leaves payment 50 intact.
	if err := deleteInvoicePaidAmount(ctx, pool, 10, rowID); err != nil {
		t.Fatalf("deleteInvoicePaidAmount: %v", err)
	}
	var payCount int
	if err := pool.QueryRow(ctx, `SELECT status::text FROM finance_invoices.posted_invoices WHERE id = 10`).Scan(&status); err != nil {
		t.Fatalf("query status: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM finance_invoices.invoice_paid_amounts WHERE posted_invoice_id = 10`).Scan(&ipaCount); err != nil {
		t.Fatalf("query ipa count: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM finance_payments.payments WHERE id = 50`).Scan(&payCount); err != nil {
		t.Fatalf("query payment count: %v", err)
	}
	if status != StatusSent || ipaCount != 0 || payCount != 1 {
		t.Fatalf("after delete: status=%q ipaCount=%d payCount=%d, want Sent / 0 / 1", status, ipaCount, payCount)
	}
}
