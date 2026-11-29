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

func TestTaxRoutesAndValidation422(t *testing.T) {
	app := newTestApp(t)

	if got := routePath(app, nameDetail, "id", "4"); got != "/dashboard/finance-taxes/t/4" {
		t.Fatalf("routePath(detail, id, 4) = %q, want /dashboard/finance-taxes/t/4", got)
	}

	req := httptest.NewRequest(http.MethodGet, routePath(app, nameList), nil)
	rec := httptest.NewRecorder()
	routeHandler(t, app, nameList).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, routePath(app, nameCreate), nil)
	req.Header.Set("X-Test-User", "1:admin:1")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	rec = httptest.NewRecorder()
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

	req = httptest.NewRequest(http.MethodPost, routePath(app, nameCreateSubmit)+"?for=tax", strings.NewReader("name=&percentage=-5&tax_type=levied"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Test-User", "1:admin:1")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	rec = httptest.NewRecorder()
	routeHandler(t, app, nameCreateSubmit).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || strings.Contains(rec.Body.String(), "<lariv-modal>") {
		t.Fatalf("POST invalid status=%d, body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "for=tax") {
		t.Fatalf("422 form dropped the picker target: %s", rec.Body.String())
	}
}
