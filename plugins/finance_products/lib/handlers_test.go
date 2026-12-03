package lib

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_products/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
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
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "config")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_accounts", "preferences_addons")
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
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

func routeHandler(t *testing.T, app *core.App, name string) http.Handler {
	t.Helper()
	key, _ := httplib.Key(app, routeOwner, name)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	r, err := (*routes)[key](app)
	if err != nil {
		t.Fatalf("route %s: %v", key, err)
	}
	return r.Handler
}

func TestProductRoutesAndValidation422(t *testing.T) {
	app := newTestApp(t)

	req := httptest.NewRequest(http.MethodGet, routePath(app, nameCreate), nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	rec := httptest.NewRecorder()
	routeHandler(t, app, nameCreate).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<lariv-layout-topbar>") {
		t.Fatalf("GET full-page route with Sec-Fetch-Dest=empty status=%d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, routePath(app, nameCreate+"_partial"), nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	rec = httptest.NewRecorder()
	routeHandler(t, app, nameCreate+"_partial").ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<lariv-modal>") {
		t.Fatalf("GET create modal status=%d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, routePath(app, nameCreateSubmit), strings.NewReader("name=&sales_price_formula="))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:admin:1")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	rec = httptest.NewRecorder()
	routeHandler(t, app, nameCreateSubmit).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || strings.Contains(rec.Body.String(), "<lariv-modal>") {
		t.Fatalf("POST invalid status=%d, body=%s", rec.Code, rec.Body.String())
	}
}

func TestProductVariableRowsKeepSchemaOrder(t *testing.T) {
	raw := `{"weight": {"type": "weight", "accepted_unit": "kg"}, "pierces": {"type": "quantity", "accepted_unit": "Number"}, "width": "length"}`
	rows := productVariableRows(raw)
	if len(rows) != 3 {
		t.Fatalf("rows = %#v", rows)
	}
	if rows[0] != (fragments.VariableRow{Name: "weight", Type: "Weight", Unit: "kg"}) {
		t.Fatalf("weight row = %#v", rows[0])
	}
	if rows[1] != (fragments.VariableRow{Name: "pierces", Type: "Quantity", Unit: "Number"}) {
		t.Fatalf("pierces row = %#v", rows[1])
	}
	if rows[2].Name != "width" || rows[2].Type != "Length" || rows[2].Unit == "" {
		t.Fatalf("width row = %#v", rows[2])
	}
	if productVariableRows("{}") != nil || productVariableRows("") != nil {
		t.Fatal("empty schema should render no rows")
	}
}

func TestDetailPageRendersVariableAndJournalTables(t *testing.T) {
	var buf bytes.Buffer
	err := fragments.DetailPage(fragments.DetailView{
		Title:        "Plate",
		Name:         "Plate",
		Kind:         "Goods",
		PriceFormula: `weight * decimal("4")`,
		Variables: []fragments.VariableRow{
			{Name: "weight", Type: "Weight", Unit: "kg"},
			{Name: "pierces", Type: "Quantity", Unit: "Number"},
		},
		JournalName: "General",
		JournalHref: "/dashboard/finance/journals/4",
		TemplateLines: []fragments.JournalLineRow{
			{Account: "10201 — Accounts, Notes And Loans Receivable", Formula: "unit_rate"},
			{Account: "40101 — Goods", Formula: "-unit_rate"},
		},
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if strings.Contains(html, "accepted_unit") || strings.Contains(html, `{"weight"`) {
		t.Fatalf("raw variable json leaked: %s", html)
	}
	for _, want := range []string{
		`title="Variables"`,
		`title="Journal Template"`,
		`<lariv-field-link label="Journal" href="/dashboard/finance/journals/4">`,
		`>General</lariv-field-link>`,
		">Name<",
		">Type<",
		">Unit<",
		">Account<",
		">Formula<",
		">weight<",
		">kg<",
		"10201 — Accounts, Notes And Loans Receivable",
		">unit_rate<",
		">-unit_rate<",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("detail html missing %q", want)
		}
	}
}

func TestPriceProductLineWithVariablesAndQuantity(t *testing.T) {
	p := Product{
		ID:                1,
		Name:              "Steel Plate",
		Variables:         `{"weight":{"type":"weight","accepted_unit":"kg"}}`,
		SalesPriceFormula: `weight * 10 + quantity`,
	}
	qty := mustTestDecimal(t, "3")
	rate, preTax, err := priceProductLine(p, qty, formula.Zero, `{"weight":{"kind":"weight","value":"2500","unit":"g"}}`)
	if err != nil {
		t.Fatalf("priceProductLine: %v", err)
	}
	if rate.String() != "28" {
		t.Fatalf("rate = %s, want 28", rate.String())
	}
	if preTax.String() != "84" {
		t.Fatalf("preTax = %s, want 84", preTax.String())
	}
}

func mustTestDecimal(t *testing.T, s string) formula.Decimal {
	t.Helper()
	d, err := formula.ParseDecimal(s)
	if err != nil {
		t.Fatalf("ParseDecimal(%q): %v", s, err)
	}
	return d
}
