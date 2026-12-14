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
	"github.com/lariv-in/lariv/plugins/finance_invoices/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	customer "github.com/lariv-in/lariv/plugins/transacting_party/lib"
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

func TestInvoiceRoutesAndValidation422(t *testing.T) {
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

	exportKey, _ := httplib.Key(app, routeOwner, namePostedExport)
	exportRoute, exportErr := routes[exportKey](app)
	if exportErr != nil || exportRoute.Path != "/dashboard/finance-invoices/posted/export.xlsx" {
		t.Fatalf("posted export route not registered: key=%q err=%v", exportKey, exportErr)
	}

	req := httptest.NewRequest(http.MethodPost, routePath(app, nameDraftCreateSub), strings.NewReader("transacting_party_id=0&datetime=bad&lines=[]"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:admin:1")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	rec := httptest.NewRecorder()
	r.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || strings.Contains(rec.Body.String(), "<lariv-modal>") {
		t.Fatalf("POST invalid status=%d body=%s", rec.Code, rec.Body.String())
	}

	app.SetItem(customer.TransactingPartyDisplayNameFunc(func(_ context.Context, id int64) string {
		if id == 42 {
			return "Acme Corp"
		}
		return ""
	}), "transacting_party", "services", "display_name")

	req2 := httptest.NewRequest(http.MethodPost, routePath(app, nameDraftCreateSub), strings.NewReader("transacting_party_id=42&datetime=bad&lines=[]"))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.Header.Set("X-Test-User", "1:admin:1")
	req2.Header.Set("Sec-Fetch-Dest", "empty")
	rec2 := httptest.NewRecorder()
	r.Handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST invalid with party status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	if !strings.Contains(rec2.Body.String(), `display="Acme Corp"`) {
		t.Fatalf("expected transacting_party display attribute on re-render, got:\n%s", rec2.Body.String())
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

	quotKey, _ := httplib.Key(app, routeOwner, nameQuotationCreate)
	quotRoute, _ := routes[quotKey](app)
	quotReq := httptest.NewRequest(http.MethodGet, routePath(app, nameQuotationCreate), nil)
	quotReq.Header.Set("X-Test-User", "1:admin:1")
	quotRec := httptest.NewRecorder()
	quotRoute.Handler.ServeHTTP(quotRec, quotReq)
	if quotRec.Code != http.StatusOK {
		t.Fatalf("GET quotation create status=%d body=%s", quotRec.Code, quotRec.Body.String())
	}
	if !strings.Contains(quotRec.Body.String(), `<lariv-input-key-value name="references" label="References" value="[]"`) {
		t.Fatalf("expected default empty references on quotation create form, got:\n%s", quotRec.Body.String())
	}
}

func TestDuplicateButtonAndRoutes(t *testing.T) {
	var buf bytes.Buffer
	err := fragments.DetailPage(fragments.DetailView{
		Title:           "Draft invoice #7",
		PDFHref:         "/dashboard/finance-invoices/i/7/pdf",
		DuplicateAction: "/dashboard/finance-invoices/i/7/duplicate",
		EditHref:        "/dashboard/finance-invoices/i/7/edit",
		CreateDraftHref: "/dashboard/finance-invoices/quotations/7/create-draft",
		PostHref:        "/dashboard/finance-invoices/i/7/post",
		NewDraftHref:    "/dashboard/finance-invoices/posted/7/new-draft",
		ResetDraftHref:  "/dashboard/finance-invoices/posted/7/reset-draft",
		PayHref:         "/dashboard/finance-invoices/posted/7/pay",
		CancelHref:      "/dashboard/finance-invoices/posted/7/cancel",
	}).Render(context.Background(), &buf)
	if err != nil {
		t.Fatalf("DetailPage.Render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/i/7/pdf" icon="file-type-pdf" aria-label="PDF" title="PDF" shape="square" variant="plain"></lariv-button-modal>`,
		`<lariv-button-post slot="actions" action="/dashboard/finance-invoices/i/7/duplicate" icon="copy" aria-label="Duplicate" title="Duplicate" shape="square" variant="plain"></lariv-button-post>`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/i/7/edit" icon="pencil" aria-label="Edit" title="Edit" shape="square" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/quotations/7/create-draft" icon="file-plus" aria-label="Create Draft" title="Create Draft" shape="square" variant="primary"></lariv-button-modal>`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/i/7/post" icon="send" aria-label="Post" title="Post" shape="square" variant="primary"></lariv-button-modal>`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/posted/7/new-draft" icon="file-plus" aria-label="New Draft" title="New Draft" shape="square" variant="primary"></lariv-button-modal>`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/posted/7/reset-draft" icon="arrow-back-up" aria-label="Reset to Draft" title="Reset to Draft" shape="square" variant="plain"></lariv-button-modal>`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/posted/7/pay" icon="cash" aria-label="Record Payment" title="Record Payment" shape="square" variant="primary"></lariv-button-modal>`,
		`<lariv-button-modal slot="actions" href="/dashboard/finance-invoices/posted/7/cancel" icon="ban" aria-label="Cancel" title="Cancel" shape="square" variant="error"></lariv-button-modal>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("DetailPage missing icon button %q:\n%s", want, html)
		}
	}

	var emptyBuf bytes.Buffer
	if err := fragments.DetailPage(fragments.DetailView{Title: "Draft invoice #7"}).Render(context.Background(), &emptyBuf); err != nil {
		t.Fatalf("DetailPage.Render empty: %v", err)
	}
	if strings.Contains(emptyBuf.String(), `icon="copy"`) {
		t.Fatalf("DetailPage rendered duplicate button when DuplicateAction is empty:\n%s", emptyBuf.String())
	}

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

	cases := []struct {
		name string
		path string
	}{
		{nameDraftDuplicate, "/dashboard/finance-invoices/i/{id}/duplicate"},
		{nameQuotationDuplicate, "/dashboard/finance-invoices/quotations/{id}/duplicate"},
		{namePostedDuplicate, "/dashboard/finance-invoices/posted/{id}/duplicate"},
		{nameCancelledDuplicate, "/dashboard/finance-invoices/cancelled/{id}/duplicate"},
	}
	for _, tc := range cases {
		key, err := httplib.Key(app, routeOwner, tc.name)
		if err != nil {
			t.Fatalf("httplib.Key(%q): %v", tc.name, err)
		}
		rt, err := routes[key](app)
		if err != nil {
			t.Fatalf("route %q: %v", tc.name, err)
		}
		if rt.Method != http.MethodPost || rt.Path != tc.path {
			t.Fatalf("route %q = (%s %s), want (POST %s)", tc.name, rt.Method, rt.Path, tc.path)
		}
	}
}
