package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_purchases/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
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

func TestPurchaseRoutesAndValidation422(t *testing.T) {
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
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	key, _ := httplib.Key(app, routeOwner, nameDraftCreateSub)
	r, _ := routes[key](app)

	req := httptest.NewRequest(http.MethodPost, routePath(app, nameDraftCreateSub), strings.NewReader("transacting_party_id=0&datetime=bad&lines=[]"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:admin:1")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	rec := httptest.NewRecorder()
	r.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || strings.Contains(rec.Body.String(), "<lariv-modal>") {
		t.Fatalf("POST invalid status=%d body=%s", rec.Code, rec.Body.String())
	}

	draftKey, _ := httplib.Key(app, routeOwner, nameDraftCreate)
	draftRoute, _ := routes[draftKey](app)
	draftReq := httptest.NewRequest(http.MethodGet, routePath(app, nameDraftCreate), nil)
	draftReq.Header.Set("X-Test-User", "1:admin:1")
	draftRec := httptest.NewRecorder()
	draftRoute.Handler.ServeHTTP(draftRec, draftReq)
	if draftRec.Code != http.StatusOK {
		t.Fatalf("GET draft create status=%d body=%s", draftRec.Code, draftRec.Body.String())
	}
	if !strings.Contains(draftRec.Body.String(), `<lariv-input-key-value name="references" label="References" value="[]"`) {
		t.Fatalf("expected default empty references on draft create form, got:\n%s", draftRec.Body.String())
	}
}

func TestPurchaseHubDefaultColumns(t *testing.T) {
	purchaseSpecs := []webcomponents.ColumnSpec{
		{Key: "internal_number", Label: "Internal Number", Default: true},
		{Key: "number", Label: "Number", Default: true},
		{Key: "transacting_party", Label: "Transacting party", Default: true},
		{Key: "date", Label: "Date", Default: true},
		{Key: "delivery_date", Label: "Delivery Date"},
		{Key: "references", Label: "References"},
		{Key: "payment_reference", Label: "Payment Ref"},
		{Key: "bank_account", Label: "Bank Account"},
		{Key: "vnode", Label: "Attachment"},
		{Key: "remarks", Label: "Remarks"},
		{Key: "total", Label: "Total", Default: true},
	}
	cols, enabled, encoded := webcomponents.ParseColumns("", purchaseSpecs)
	if encoded != "" {
		t.Fatalf("encoded = %q, want empty", encoded)
	}
	defaultCols := webcomponents.DefaultColumns(purchaseSpecs)
	if defaultCols != "internal_number,number,transacting_party,date,total" {
		t.Fatalf("DefaultColumns = %q, want internal_number,number,transacting_party,date,total", defaultCols)
	}
	var buf bytes.Buffer
	err := fragments.HubPage(fragments.HubView{
		Title:          "Draft Purchases",
		StorageKey:     "finance-purchases-draft",
		Action:         "/dashboard/finance-purchases/drafts",
		DefaultColumns: defaultCols,
		Columns:        cols,
		Enabled:        enabled,
		Rows: []fragments.HubRow{{
			Href:             "/dashboard/finance-purchases/i/1",
			InternalNumber:   "PUR/26-27/1",
			Number:           "PO-1",
			TransactingParty: "Acme Vendor",
			Date:             "2026-01-01",
			References:       "Reference: REF-HIDDEN",
			Total:            "250.00",
		}},
		Page:     1,
		Pages:    1,
		PageSize: 12,
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		`default-columns="internal_number,number,transacting_party,date,total"`,
		`data-column="references"`,
		`<span>PUR/26-27/1</span>`,
		`<span>PO-1</span>`,
		`<span>Acme Vendor</span>`,
		`<span>2026-01-01</span>`,
		`<lariv-field-decimal inline style="decimal" minimum-fraction-digits="0" maximum-fraction-digits="0">250.00</lariv-field-decimal>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("purchase hub missing %q\n%s", want, html)
		}
	}
	if strings.Contains(html, "REF-HIDDEN") {
		t.Errorf("non-default column rendered by default\n%s", html)
	}
}

func TestLineInputTaxesJSONRoundTrip(t *testing.T) {
	lines := []LineInput{{
		ProductName: "Consulting",
		TaxIDs:      []int64{3, 4},
		TaxLabels:   map[int64]string{3: "GST (18%)", 4: "Cess (1%)"},
		TaxRates: map[int64]LineTaxRate{
			3: {Percentage: "18", TaxType: "levied"},
			4: {Percentage: "1", TaxType: "withholding"},
		},
	}}
	raw, err := json.Marshal(lines)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var got []LineInput
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if len(got) != 1 || len(got[0].TaxIDs) != 2 || got[0].TaxIDs[0] != 3 || got[0].TaxIDs[1] != 4 {
		t.Fatalf("TaxIDs round-trip = %+v", got)
	}
	if got[0].TaxLabels[3] != "GST (18%)" || got[0].TaxRates[4].TaxType != "withholding" {
		t.Fatalf("TaxLabels/TaxRates round-trip = %+v", got[0])
	}
}
