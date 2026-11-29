package lib

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	jsondifflib "github.com/lariv-in/lariv/plugins/lariv_jsondiff/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type testActorKey struct{}

// testGuard stands in for users.guards.auth. Header format: "id:role:superuser" (e.g. "1:admin:0").
func testGuard(_ *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get("X-Test-User")
		if raw == "" {
			http.Redirect(w, r, "/users/login", http.StatusSeeOther)
			return
		}
		actor := actorFromHeader(raw)
		ctx := context.WithValue(r.Context(), testActorKey{}, actor)
		if tz := r.Header.Get("X-Test-TZ"); tz != "" {
			ctx = context.WithValue(ctx, usersLib.CtxTZ, tz)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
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

func installStubUserModel(app *core.App) {
	id := &pgdb.Field[int64]{Column: "id", Required: true, HasDef: true}
	name := &pgdb.Field[string]{Column: "name", Required: true}
	email := &pgdb.Field[*string]{Column: "email"}
	app.SetItem(&pgdb.Model{
		Schema:             "users",
		Table:              "users",
		DefaultSearchField: "name",
		Fields:             []pgdb.ModelField{id, name, email},
	}, "models", "lariv", "user")
}

func newTestApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, migration.BusNamespace, migration.AfterHooksKey)
	app.SetItem(&map[string]any{}, pgdb.BusNamespace, pgdb.PrepareConnKey)
	app.SetItem(&map[string]any{}, "config")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")

	installStubUserModel(app)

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
	if err := jsondifflib.RegisterComponents(app); err != nil {
		t.Fatalf("jsondiff components: %v", err)
	}

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	if _, err := httplib.Mount(app, "users", "user", http.MethodGet, "/users/{id}", func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	}); err != nil {
		t.Fatalf("users user route: %v", err)
	}
	if err := httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("<div>topbar</div>")
	})); err != nil {
		t.Fatalf("users topbar fragment: %v", err)
	}
	return app
}

func mountRoutes(t *testing.T, app *core.App) *http.ServeMux {
	t.Helper()
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		t.Fatal("routes missing")
	}
	mux := http.NewServeMux()
	for name, getter := range *routes {
		if !strings.HasPrefix(name, "GET ") && !strings.HasPrefix(name, "QUERY ") {
			continue
		}
		route, err := getter(app)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		mux.Handle(route.String(), route.Handler)
	}
	return mux
}
