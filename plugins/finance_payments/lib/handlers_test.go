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
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	"github.com/lariv-in/lariv/plugins/finance_payments/lib/fragments"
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

func TestPaymentRoutesAndValidation422(t *testing.T) {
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
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	key, _ := httplib.Key(app, routeOwner, nameCreateSubmit)
	r, _ := routes[key](app)

	req := httptest.NewRequest(http.MethodPost, routePath(app, nameCreateSubmit), strings.NewReader("transacting_party_id=0&amount=-10&datetime=bad"))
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
	app.SetItem(financeaccounts.JournalLabelsFunc(func(_ context.Context, ids []int64) (map[int64]string, error) {
		out := map[int64]string{}
		for _, id := range ids {
			if id == 7 {
				out[id] = "Bank Journal"
			}
		}
		return out, nil
	}), "finance_accounts", "services", "journal_labels")

	createKey, _ := httplib.Key(app, routeOwner, nameCreate)
	createRoute, _ := routes[createKey](app)
	getReq := httptest.NewRequest(http.MethodGet, routePath(app, nameCreate)+"?TransactingPartyID=42", nil)
	getReq.Header.Set("X-Test-User", "1:admin:1")
	getReq.Header.Set("Sec-Fetch-Dest", "empty")
	getRec := httptest.NewRecorder()
	createRoute.Handler.ServeHTTP(getRec, getReq)
	getBody := getRec.Body.String()
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET create status=%d", getRec.Code)
	}
	if !strings.Contains(getBody, `<lariv-input-many-to-many id="taxes" name="tax_ids"`) ||
		!strings.Contains(getBody, `table-href="/dashboard/finance-taxes/selected"`) {
		t.Fatalf("expected many-to-many tax picker in create form, got: %s", getBody)
	}
	if !strings.Contains(getBody, `display="Acme Corp"`) {
		t.Fatalf("expected transacting party display name in create form, got: %s", getBody)
	}

	errReq := httptest.NewRequest(http.MethodPost, routePath(app, nameCreateSubmit), strings.NewReader("transacting_party_id=42&journal_id=7&amount=-10&datetime=bad"))
	errReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	errReq.Header.Set("X-Test-User", "1:admin:1")
	errReq.Header.Set("Sec-Fetch-Dest", "empty")
	errRec := httptest.NewRecorder()
	r.Handler.ServeHTTP(errRec, errReq)
	errBody := errRec.Body.String()
	if errRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST invalid with labels status=%d", errRec.Code)
	}
	if !strings.Contains(errBody, `display="Acme Corp"`) || !strings.Contains(errBody, `display="Bank Journal"`) {
		t.Fatalf("expected party and journal display labels on 422 re-render, got: %s", errBody)
	}
}

func TestPickerPageCreateButton(t *testing.T) {
	var buf bytes.Buffer
	if err := fragments.PickerPage(fragments.PickerView{
		Title:      "Select Payment",
		Action:     "/dashboard/finance-payments/payments/select",
		CreateHref: "/dashboard/finance-payments/payments/create?TransactingPartyID=42&for=partial_payment",
		ForID:      "partial_payment",
	}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("PickerPage.Render: %v", err)
	}
	html := buf.String()
	want := `<lariv-button-modal slot="actions" href="/dashboard/finance-payments/payments/create?TransactingPartyID=42&amp;for=partial_payment" icon="plus" aria-label="New payment" shape="square" size="sm" variant="plain"></lariv-button-modal>`
	if !strings.Contains(html, want) {
		t.Fatalf("PickerPage missing create button %q:\n%s", want, html)
	}

	var emptyBuf bytes.Buffer
	if err := fragments.PickerPage(fragments.PickerView{
		Title:  "Select Payment",
		Action: "/dashboard/finance-payments/payments/select",
	}).Render(context.Background(), &emptyBuf); err != nil {
		t.Fatalf("PickerPage.Render empty: %v", err)
	}
	if strings.Contains(emptyBuf.String(), `aria-label="New payment"`) {
		t.Fatalf("PickerPage rendered create button when CreateHref is empty:\n%s", emptyBuf.String())
	}
}
