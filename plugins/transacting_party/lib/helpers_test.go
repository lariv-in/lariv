package lib

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	contacts "github.com/lariv-in/lariv/plugins/contacts/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type testActorKey struct{}

func testGuard(_ *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor := actorFromHeader(r.Header.Get("X-Test-User"))
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), testActorKey{}, actor)))
	})
}

func actorFromHeader(raw string) usersLib.Actor {
	parts := strings.Split(raw, ":")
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
	return actor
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
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("web components routes: %v", err)
	}
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	if err := codemirror.RegisterComponents(app); err != nil {
		t.Fatalf("codemirror components: %v", err)
	}
	if err := codemirror.SeedDefaultLanguages(app); err != nil {
		t.Fatalf("codemirror languages: %v", err)
	}
	if err := httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("")
	})); err != nil {
		t.Fatalf("users topbar fragment: %v", err)
	}

	// Stub external companies & contacts routes and services.
	if _, err := httplib.Mount(app, "companies", "select", http.MethodGet, "/dashboard/companies/pick", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}); err != nil {
		t.Fatalf("stub companies.select: %v", err)
	}
	if _, err := httplib.Mount(app, "companies", "detail", http.MethodGet, "/dashboard/companies/{id}", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}); err != nil {
		t.Fatalf("stub companies.detail: %v", err)
	}
	if _, err := httplib.Mount(app, "contacts", "select", http.MethodGet, "/dashboard/contacts/pick", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}); err != nil {
		t.Fatalf("stub contacts.select: %v", err)
	}
	if _, err := httplib.Mount(app, "contacts", "detail", http.MethodGet, "/dashboard/contacts/{id}", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}); err != nil {
		t.Fatalf("stub contacts.detail: %v", err)
	}
	app.SetItem(companies.CompanyDisplayLabelFunc(func(_ context.Context, id int64) (string, error) {
		if id == 1 {
			return "Acme Corp", nil
		}
		return "", nil
	}), "companies", "services", "company_display_label")
	app.SetItem(companies.GetCompanyFunc(func(_ context.Context, id int64) (companies.Company, error) {
		if id == 1 {
			return companies.Company{ID: 1, Name: "Acme Corp"}, nil
		}
		return companies.Company{}, NotFoundError{Message: "company not found"}
	}), "companies", "services", "get_company")
	app.SetItem(contacts.GetContactFunc(func(_ context.Context, id int64) (contacts.Contact, error) {
		if id == 1 {
			return contacts.Contact{ID: 1, Name: "Ada Lovelace"}, nil
		}
		return contacts.Contact{}, NotFoundError{Message: "contact not found"}
	}), "contacts", "services", "get_contact")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

func routeHandler(t *testing.T, app *core.App, name string) http.Handler {
	t.Helper()
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok || routes == nil {
		t.Fatal("routes map missing")
	}
	key, err := httplib.Key(app, routeOwner, name)
	if err != nil {
		t.Fatalf("httplib.Key(%s): %v", name, err)
	}
	getter, ok := (*routes)[key]
	if !ok {
		t.Fatalf("route %s missing", key)
	}
	route, err := getter(app)
	if err != nil {
		t.Fatalf("getter(%s): %v", key, err)
	}
	return route.Handler
}
