package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
	"github.com/spf13/cobra"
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
	if actor.UserID == 0 {
		actor.UserID = 1
		actor.Role = usersLib.RoleSuperuser
		actor.Superuser = true
	}
	return actor
}

func testCurrentUser(ctx context.Context) (int64, string, bool, bool) {
	actor, ok := ctx.Value(testActorKey{}).(usersLib.Actor)
	if !ok || actor.UserID == 0 {
		return 1, usersLib.RoleSuperuser, true, true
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
	app.SetItem(&map[string]*cobra.Command{}, "commands")
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("web components routes: %v", err)
	}
	webcomponents.SeedTopbarButtons(app)
	webcomponents.SeedHeadNodes(app)
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	if err := codemirror.RegisterComponents(app); err != nil {
		t.Fatalf("codemirror components: %v", err)
	}
	if err := codemirror.SeedDefaultLanguages(app); err != nil {
		t.Fatalf("codemirror languages: %v", err)
	}
	if err := usersLib.Install(app); err != nil {
		t.Fatalf("users install: %v", err)
	}
	// Tasks must own the auth guard. users.Install publishes the real session guard.
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")
	app.SetItem(func(path, source string, order int) error {
		app.SetItem(source, "pwa", "sw_modules", path)
		return nil
	}, "pwa", "services", "register_sw")
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

func handlerFor(t *testing.T, app *core.App, name string) http.Handler {
	t.Helper()
	key, err := httplib.Key(app, routeOwner, name)
	if err != nil {
		t.Fatal(err)
	}
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok || routes == nil {
		t.Fatal("routes missing")
	}
	getter, ok := (*routes)[key]
	if !ok {
		t.Fatalf("missing route %s", key)
	}
	route, err := getter(app)
	if err != nil {
		t.Fatal(err)
	}
	return route.Handler
}

func TestInstallPublishesTileRoutesAndPush(t *testing.T) {
	app := newTestApp(t)
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if !ok || apps == nil {
		t.Fatal("dashboard apps missing")
	}
	raw, ok := (*apps)["p_tasks"]
	if !ok {
		t.Fatal("missing p_tasks tile")
	}
	tile, ok := raw.(dashboard.AppTile)
	if !ok {
		t.Fatalf("tile type %T", raw)
	}
	if _, _, ok := webcomponents.IconSVG(tile.Icon); !ok {
		t.Fatalf("icon %q is not a Tabler icon", tile.Icon)
	}
	if tile.Route == "" {
		t.Fatal("tile route is empty")
	}
	if !usersLib.Allowed(app, allowView, usersLib.RoleAdmin) || !usersLib.Allowed(app, allowView, usersLib.RoleUnassigned) {
		t.Fatal("view allowlist")
	}
	if usersLib.Allowed(app, allowMutate, usersLib.RoleAdmin) {
		t.Fatal("mutate allowlist should be superuser only")
	}
	if err := usersLib.SetAllowlist(app, allowView, []string{}); err != nil {
		t.Fatal(err)
	}
	if usersLib.Allowed(app, allowView, usersLib.RoleAdmin) {
		t.Fatal("allowlist overwrite kept admin")
	}
	if !usersLib.Allowed(app, allowView, usersLib.RoleSuperuser) {
		t.Fatal("superuser lost view access")
	}
	if _, ok := app.GetItem[string]("pwa", "sw_modules", "/sw/tasks.js"); !ok {
		t.Fatal("service worker module was not registered")
	}
	req := httptest.NewRequest(http.MethodGet, "/dashboard/tasks", nil)
	req.Header.Set("X-Test-User", "4:nope:0")
	rec := httptest.NewRecorder()
	handlerFor(t, app, nameTaskList).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unknown role status %d body %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/partials/dashboard/tasks/create", nil)
	req.Header.Set("X-Test-User", "1:superuser:1")
	req.SetPathValue("id", "")
	rec = httptest.NewRecorder()
	handlerFor(t, app, nameTaskCreate+"_partial").ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("create partial %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Count(body, "<lariv-modal") != 1 || strings.Contains(body, "<svg") || !strings.Contains(body, "<lariv-form") {
		t.Fatalf("create partial markup %s", body)
	}
	if !strings.Contains(body, "<head>") && !strings.Contains(body, "<script") {
		t.Fatal("partial document did not include scripts")
	}
}
