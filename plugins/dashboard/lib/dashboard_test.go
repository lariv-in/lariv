package lib

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type testRoleKey struct{}

// requireStub stands in for users' RequireAuth: it redirects when no role header is set.
func requireStub(_ *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role := r.Header.Get("X-Test-Role")
		if role == "" {
			http.Redirect(w, r, "/users/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), testRoleKey{}, role)))
	})
}

// optionalStub stands in for users' OptionalAuth: it attaches a role when one is set.
func optionalStub(_ *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if role := r.Header.Get("X-Test-Role"); role != "" {
			r = r.WithContext(context.WithValue(r.Context(), testRoleKey{}, role))
		}
		next.ServeHTTP(w, r)
	})
}

func roleStub(ctx context.Context) (string, bool, bool) {
	role, ok := ctx.Value(testRoleKey{}).(string)
	return role, role == "superuser", ok
}

func renderTopbarStub(_ *core.App, _ context.Context) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "<div>topbar</div>")
		return err
	})
}

// newTestApp builds the bus the way the provide phase and users would, then installs the dashboard.
func newTestApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatal(err)
	}
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	webcomponents.SeedTopbarButtons(app)

	app.SetItem(requireStub, "users", "guards", "auth")
	app.SetItem(optionalStub, "users", "guards", "optional_auth")
	app.SetItem(roleStub, "users", "current_role")
	addRoute(t, app, "users", "login", "/users/login")
	if err := httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(renderTopbarStub)); err != nil {
		t.Fatal(err)
	}
	if err := webcomponents.AddTopbarButton(app, webcomponents.TopbarButton{
		Key:      "users.account",
		Order:    1000,
		Fragment: "lariv.users.topbar",
	}); err != nil {
		t.Fatal(err)
	}
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

// stubOwner is the bus namespace for routes a test mounts to stand in for other plugins.
const stubOwner = "stub"

// addRoute mounts a plain route as owner/name, so tiles and redirects can reference it. It returns the key.
func addRoute(t *testing.T, app *core.App, owner, name, path string) string {
	t.Helper()
	key, err := httplib.Mount(app, owner, name, http.MethodGet, path, func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	})
	if err != nil {
		t.Fatalf("mount %s.%s: %v", owner, name, err)
	}
	return key
}

// pathOf returns the path of a mounted dashboard or stub route.
func pathOf(t *testing.T, app *core.App, owner, name string) string {
	t.Helper()
	path, err := httplib.Path(app, owner, name)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func addTile(app *core.App, tile AppTile) {
	app.SetItem(tile, "dashboard", "apps", tile.Key)
}

func handlerFor(t *testing.T, app *core.App, owner, name string) http.Handler {
	t.Helper()
	key, err := httplib.Key(app, owner, name)
	if err != nil {
		t.Fatal(err)
	}
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		t.Fatal("routes missing")
	}
	getter := (*routes)[key]
	if getter == nil {
		t.Fatalf("missing route %s", key)
	}
	route, err := getter(app)
	if err != nil {
		t.Fatal(err)
	}
	return route.Handler
}

func doRequest(handler http.Handler, method, target, role string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if role != "" {
		req.Header.Set("X-Test-Role", role)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func tileNames(tiles []AppTile) []string {
	names := make([]string, 0, len(tiles))
	for _, tile := range tiles {
		names = append(names, tile.VerboseName)
	}
	return names
}

func TestVisibleAppsFiltersByRoleAndSorts(t *testing.T) {
	app := newTestApp(t)
	usersRoute := addRoute(t, app, stubOwner, "users", "/users")
	tasksRoute := addRoute(t, app, stubOwner, "tasks", "/tasks")
	addTile(app, AppTile{Key: "p_users", VerboseName: "Users", Route: usersRoute, Icon: "users", Type: PluginTypeApp, Roles: []string{"admin"}})
	addTile(app, AppTile{Key: "p_tasks", VerboseName: "Tasks", Route: tasksRoute, Icon: "clock", Type: PluginTypeApp})
	addTile(app, AppTile{Key: "p_hidden", VerboseName: "Hidden", Route: tasksRoute, Icon: "x", Type: PluginTypeAddon})

	superuser, err := visibleApps(app, "superuser", true)
	if err != nil {
		t.Fatal(err)
	}
	if got := tileNames(superuser); !slices.Equal(got, []string{"Tasks", "Users"}) {
		t.Fatalf("superuser sees %v; want [Tasks Users] with the addon hidden", got)
	}

	admin, err := visibleApps(app, "admin", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := tileNames(admin); !slices.Equal(got, []string{"Users"}) {
		t.Fatalf("admin sees %v; want [Users]", got)
	}

	unassigned, err := visibleApps(app, "unassigned", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(unassigned) != 0 {
		t.Fatalf("unassigned sees %v; want nothing", tileNames(unassigned))
	}
}

func TestSetItemOverwritesSameKey(t *testing.T) {
	app := newTestApp(t)
	tasksRoute := addRoute(t, app, stubOwner, "tasks", "/tasks")
	addTile(app, AppTile{Key: "p_tasks", VerboseName: "Old", Route: tasksRoute, Type: PluginTypeApp})
	addTile(app, AppTile{Key: "p_tasks", VerboseName: "New", Route: tasksRoute, Type: PluginTypeApp})

	tiles, err := visibleApps(app, "superuser", true)
	if err != nil {
		t.Fatal(err)
	}
	if got := tileNames(tiles); !slices.Equal(got, []string{"New"}) {
		t.Fatalf("tiles %v; want only the latest registration", got)
	}
}

func TestRoleRouteOverridesOnlyThatRole(t *testing.T) {
	app := newTestApp(t)
	tasksRoute := addRoute(t, app, stubOwner, "tasks", "/tasks")
	exportRoute := addRoute(t, app, stubOwner, "export", "/export")
	addTile(app, AppTile{
		Key:         "p_import",
		VerboseName: "Import",
		Route:       tasksRoute,
		Type:        PluginTypeApp,
		Roles:       []string{"accountant", "admin"},
		RoleRoutes:  map[string]string{"accountant": exportRoute},
	})

	accountant, err := visibleApps(app, "accountant", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(accountant) != 1 || accountant[0].Route != exportRoute {
		t.Fatalf("accountant route = %+v; want the /export override", accountant)
	}

	admin, err := visibleApps(app, "admin", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(admin) != 1 || admin[0].Route != tasksRoute {
		t.Fatalf("admin route = %+v; want the default /tasks route", admin)
	}
}

func TestRoutePathResolvesByName(t *testing.T) {
	app := newTestApp(t)
	path, err := httplib.Path(app, routeOwner, nameLaunchpad)
	if err != nil {
		t.Fatal(err)
	}
	if path != "/dashboard" {
		t.Fatalf("dashboard path = %q", path)
	}
	if _, err := httplib.PathForKey(app, "GET /missing"); err == nil {
		t.Fatal("unknown route resolved")
	}
}

func TestUsersHomeIsLaunchpad(t *testing.T) {
	app := newTestApp(t)
	want, err := httplib.Key(app, routeOwner, nameLaunchpad)
	if err != nil {
		t.Fatal(err)
	}
	key, ok := app.GetItem[string]("users", "home")
	if !ok || key != want {
		t.Fatalf("users.home = %q, %v; want %q", key, ok, want)
	}
	path, err := httplib.PathForKey(app, key)
	if err != nil || path != "/dashboard" {
		t.Fatalf("users.home resolves to %q, %v; want /dashboard", path, err)
	}
}

func TestLaunchpadRequiresSession(t *testing.T) {
	app := newTestApp(t)
	handler := handlerFor(t, app, routeOwner, nameLaunchpad)

	guest := doRequest(handler, http.MethodGet, pathOf(t, app, routeOwner, nameLaunchpad), "")
	if guest.Code != http.StatusSeeOther || guest.Header().Get("Location") != "/users/login" {
		t.Fatalf("guest got %d to %q; want 303 to /users/login", guest.Code, guest.Header().Get("Location"))
	}

	member := doRequest(handler, http.MethodGet, pathOf(t, app, routeOwner, nameLaunchpad), "admin")
	if member.Code != http.StatusOK {
		t.Fatalf("logged-in got %d; want 200", member.Code)
	}
}

func TestRootRedirectsByLogin(t *testing.T) {
	app := newTestApp(t)
	handler := handlerFor(t, app, routeOwner, nameHome)

	guest := doRequest(handler, http.MethodGet, "/", "")
	if guest.Code != http.StatusSeeOther || guest.Header().Get("Location") != "/dashboard/users/login" {
		t.Fatalf("guest got %d to %q; want 303 to /dashboard/users/login", guest.Code, guest.Header().Get("Location"))
	}

	member := doRequest(handler, http.MethodGet, "/", "admin")
	if member.Code != http.StatusSeeOther || member.Header().Get("Location") != "/dashboard" {
		t.Fatalf("logged-in got %d to %q; want /dashboard", member.Code, member.Header().Get("Location"))
	}
}

func TestLaunchpadRendersTilesWithoutSVG(t *testing.T) {
	app := newTestApp(t)
	tasksRoute := addRoute(t, app, stubOwner, "tasks", "/tasks")
	addTile(app, AppTile{Key: "p_tasks", VerboseName: "Tasks", Route: tasksRoute, Icon: "clock", Type: PluginTypeApp})

	rec := doRequest(handlerFor(t, app, routeOwner, nameLaunchpad), http.MethodGet, pathOf(t, app, routeOwner, nameLaunchpad), "superuser")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d; body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<lariv-app-grid>`,
		`data-app-name="Tasks"`,
		`href="/tasks"`,
		`<lariv-icon name="clock"`,
		`<div>topbar</div>`,
		`/web-components/lariv-app-grid.js`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page is missing %q", want)
		}
	}
	if strings.Contains(body, "<svg") {
		t.Error("page renders an inline svg; icons must go through lariv-icon")
	}
}
