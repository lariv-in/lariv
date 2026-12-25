package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	party "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type testActorKey struct{}

func testGuard(_ *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(r.Header.Get("X-Test-User"), ":")
		var actor usersLib.Actor
		if len(parts) > 0 {
			actor.UserID, _ = strconv.ParseInt(parts[0], 10, 64)
		}
		if len(parts) > 1 {
			actor.Role = parts[1]
		}
		if len(parts) > 2 {
			actor.Superuser = parts[2] == "1"
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), testActorKey{}, actor)))
	})
}

func testCurrentUser(ctx context.Context) (int64, string, bool, bool) {
	actor, ok := ctx.Value(testActorKey{}).(usersLib.Actor)
	if !ok || actor.UserID == 0 {
		return 0, "", false, false
	}
	return actor.UserID, actor.Role, actor.Superuser, true
}

func newTestApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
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
	app.SetItem(party.SearchTransactingPartiesFunc(func(context.Context, string, int) ([]party.TransactingPartyRecord, error) {
		return []party.TransactingPartyRecord{{ID: 1, Name: "Acme Corp", Kind: "Company"}}, nil
	}), "transacting_party", "services", "search_transacting_parties")
	app.SetItem(party.ListTransactingPartiesFunc(func(context.Context, string, int, int) ([]party.TransactingPartyRecord, int64, error) {
		return []party.TransactingPartyRecord{{ID: 1, Name: "Acme Corp", Kind: "Company"}}, 30, nil
	}), "transacting_party", "services", "list_transacting_parties")
	app.SetItem(party.GetTransactingPartyFunc(func(_ context.Context, id int64) (party.TransactingPartyRecord, error) {
		return party.TransactingPartyRecord{ID: id, Name: "Acme Corp", Kind: "Company", Href: "/dashboard/companies/1"}, nil
	}), "transacting_party", "services", "get_transacting_party")

	if _, err := httplib.Mount(app, "transacting_party", "create", http.MethodGet, "/dashboard/transacting-parties/create", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}); err != nil {
		t.Fatalf("mount create stub: %v", err)
	}

	SeedExtensions(app)
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

func TestTransactingPartyListAndStatementExport(t *testing.T) {
	app := newTestApp(t)
	key, _ := httplib.Key(app, routeOwner, nameList)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	r, _ := (*routes)[key](app)

	req := httptest.NewRequest(http.MethodGet, routePath(app, nameList), nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	rec := httptest.NewRecorder()
	r.Handler.ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "Acme Corp") {
		t.Fatalf("list status=%d body=%s", rec.Code, body)
	}
	if !strings.Contains(body, `page-size="12"`) || !strings.Contains(body, "lariv-table-pagination") {
		t.Fatalf("list did not apply the table page size:\n%s", body)
	}

	xlsx, err := buildTransactingPartyStatementXLSX(context.Background(), app, "Acme Corp", 1)
	if err != nil || len(xlsx) == 0 {
		t.Fatalf("buildTransactingPartyStatementXLSX failed: %v", err)
	}
}

func getPage(t *testing.T, app *core.App, name, target string, values ...string) (int, string) {
	t.Helper()
	key, _ := httplib.Key(app, routeOwner, name)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	r, err := (*routes)[key](app)
	if err != nil {
		t.Fatalf("route %s: %v", name, err)
	}
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.SetPathValue("id", "1")
	req.Header.Set("X-Test-User", "1:admin:1")
	rec := httptest.NewRecorder()
	r.Handler.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestListHasColumnPickerSortAndCreate(t *testing.T) {
	app := newTestApp(t)
	var got party.ListTransactingPartiesParams
	app.SetItem(party.ListTransactingPartiesQueryFunc(func(_ context.Context, p party.ListTransactingPartiesParams) ([]party.TransactingPartyRecord, int64, error) {
		got = p
		return []party.TransactingPartyRecord{{ID: 1, Name: "Acme Corp", Kind: "Company"}}, 30, nil
	}), "transacting_party", "services", "list_transacting_parties_query")

	code, body := getPage(t, app, nameList, routePath(app, nameList)+"?sort=name:desc&columns=name&q=acme")
	if code != http.StatusOK {
		t.Fatalf("status=%d body=%s", code, body)
	}
	if got.Sort != "Name DESC" || got.Query != "acme" {
		t.Fatalf("service params = %+v", got)
	}
	for _, want := range []string{
		"lariv-table-enabled-columns",
		`data-column="kind"`,
		`aria-sort="descending"`,
		`href="/dashboard/transacting-parties/create"`,
		`placeholder="Search transacting parties"`,
		`columns=name`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("list body missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "<span>Kind</span>") {
		t.Errorf("Kind column rendered although columns=name:\n%s", body)
	}
}

func TestListShowsSearchError(t *testing.T) {
	app := newTestApp(t)
	app.SetItem(party.ListTransactingPartiesQueryFunc(func(context.Context, party.ListTransactingPartiesParams) ([]party.TransactingPartyRecord, int64, error) {
		return nil, 0, party.ValidationError{Message: "invalid search: boom"}
	}), "transacting_party", "services", "list_transacting_parties_query")
	code, body := getPage(t, app, nameList, routePath(app, nameList)+"?q=bad:")
	if code != http.StatusOK || !strings.Contains(body, "invalid search: boom") {
		t.Fatalf("status=%d body=%s", code, body)
	}
}

func TestDetailAndJournalPages(t *testing.T) {
	app := newTestApp(t)
	code, body := getPage(t, app, nameDetail, "/dashboard/finance/transacting-parties/1")
	if code != http.StatusOK {
		t.Fatalf("detail status=%d body=%s", code, body)
	}
	for _, want := range []string{
		`label="Kind"`,
		`label="Company"`,
		`href="/dashboard/companies/1"`,
		"<lariv-button-download",
		`icon="download"`,
		`title="Export invoices and payments"`,
		`title="Transacting party: Acme Corp"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail body missing %q:\n%s", want, body)
		}
	}

	code, body = getPage(t, app, nameJournal, "/dashboard/finance/transacting-parties/1/journal")
	if code != http.StatusOK {
		t.Fatalf("journal status=%d body=%s", code, body)
	}
	if !strings.Contains(body, "Quotations, invoices, cancelled invoices, and payments appear here") ||
		!strings.Contains(body, "<lariv-button-download") {
		t.Errorf("journal body:\n%s", body)
	}
}

func TestPartyChromeServiceScopesPeerPages(t *testing.T) {
	app := newTestApp(t)
	app.SetItem(TransactingPartySidebarLink{
		Key: "invoices", Title: "Invoices", Order: 50,
		Href: func(*core.App, int64) string { return "/dashboard/finance/transacting-parties/1/journal/invoices" },
	}, busNamespace, "sidebar_items", "invoices")

	fn, ok := app.GetItem[PartyChromeFunc](busNamespace, "services", "party_chrome")
	if !ok || fn == nil {
		t.Fatal("party_chrome service is not published")
	}
	chrome, err := fn(context.Background(), 1, "invoices", "Invoices")
	if err != nil {
		t.Fatalf("party_chrome: %v", err)
	}
	if chrome.Name != "Acme Corp" || len(chrome.Sections) == 0 || chrome.Sections[0].Title != "Transacting party: Acme Corp" {
		t.Fatalf("chrome = %+v", chrome)
	}
	var invoices *ChromeItem
	for i, it := range chrome.Sections[0].Items {
		if it.Title == "Invoices" {
			invoices = &chrome.Sections[0].Items[i]
		}
	}
	if invoices == nil || !invoices.Active || invoices.Href != "/dashboard/finance/transacting-parties/1/journal/invoices" {
		t.Fatalf("invoices item = %+v in %+v", invoices, chrome.Sections[0].Items)
	}
	last := chrome.Crumbs[len(chrome.Crumbs)-1]
	if last.Label != "Invoices" || chrome.Crumbs[2].Label != "Acme Corp" || chrome.Crumbs[2].Href == "" {
		t.Fatalf("crumbs = %+v", chrome.Crumbs)
	}
}

func TestJournalPageSummaryTotals(t *testing.T) {
	app := newTestApp(t)
	app.SetItem(financeaccounts.DefaultCurrencyFormatFunc(func(context.Context) (financeaccounts.CurrencyFormat, error) {
		return financeaccounts.CurrencyFormat{Symbol: "INR", MinorUnit: 2}, nil
	}), "finance_accounts", "services", "default_currency_format")
	app.SetItem(StatementEntriesFunc(func(context.Context, int64) ([]StatementEntry, error) {
		return []StatementEntry{
			{Number: "INV-1", Kind: StatementInvoice, Amount: dec(t, "1000.50")},
			{Number: "INV-2", Kind: StatementInvoice, Amount: dec(t, "250.00")},
		}, nil
	}), "finance_invoices", "services", "statement_entries")
	app.SetItem(StatementEntriesFunc(func(context.Context, int64) ([]StatementEntry, error) {
		return []StatementEntry{
			{Number: "PAY-1", Kind: StatementPayment, Amount: dec(t, "400.25")},
		}, nil
	}), "finance_payments", "services", "statement_entries")
	app.SetItem(JournalSection{
		Key:   "invoices",
		Title: "Invoices",
		Order: 40,
		Render: func(context.Context, *core.App, int64) (string, error) {
			return `<div id="journal-invoices-section">Invoices Table</div>`, nil
		},
	}, busNamespace, "journal_sections", "invoices")

	code, body := getPage(t, app, nameJournal, "/dashboard/finance/transacting-parties/1/journal")
	if code != http.StatusOK {
		t.Fatalf("journal status=%d body=%s", code, body)
	}
	for _, want := range []string{
		`<lariv-field-decimal label="Customer Invoiced Amount" style="currency" currency="INR" minimum-fraction-digits="2" maximum-fraction-digits="2">1250.5</lariv-field-decimal>`,
		`<lariv-field-decimal label="Amount Paid by Customer" style="currency" currency="INR" minimum-fraction-digits="2" maximum-fraction-digits="2">400.25</lariv-field-decimal>`,
		`<lariv-field-decimal label="Total Amount Pending" style="currency" currency="INR" minimum-fraction-digits="2" maximum-fraction-digits="2">850.25</lariv-field-decimal>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("journal body missing %q:\n%s", want, body)
		}
	}
	summaryIdx := strings.Index(body, `label="Customer Invoiced Amount"`)
	sectionIdx := strings.Index(body, `id="journal-invoices-section"`)
	if summaryIdx < 0 || sectionIdx < 0 || summaryIdx > sectionIdx {
		t.Errorf("expected summary section before journal sections (summaryIdx=%d, sectionIdx=%d)", summaryIdx, sectionIdx)
	}
}
