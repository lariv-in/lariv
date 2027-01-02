package lib

import (
	"context"
	"net/http"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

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
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	app.SetItem(func(context.Context) (int64, string, bool, bool) { return 1, "superuser", true, true }, "users", "current_user")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	if err := httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component { return templ.Raw("") })); err != nil {
		t.Fatalf("topbar: %v", err)
	}
	if err := httplib.Register(app, "lariv.dashboard.apps", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component { return templ.Raw("<div>apps</div>") })); err != nil {
		t.Fatalf("apps: %v", err)
	}
	SeedExtensions(app)
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

func TestInstallMountsRoutes(t *testing.T) {
	app := newTestApp(t)
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok || routes == nil {
		t.Fatal("routes missing")
	}
	if len(*routes) == 0 {
		t.Fatal("no routes mounted")
	}
	// dashboard replaced
	found := false
	for k := range *routes {
		if k == "GET /dashboard" || k == "POST /dashboard" {
			found = true
		}
	}
	if !found {
		t.Fatal("dashboard overrides not mounted")
	}
}

func TestInstallRegistersExtensionMaps(t *testing.T) {
	app := newTestApp(t)
	if len(SidebarItems(app)) == 0 {
		t.Fatal("no sidebar items")
	}
	if len(EmployeeDetailLinks(app)) == 0 {
		t.Fatal("no employee detail links")
	}
}

func TestInstallRegistersValidAppTileIcon(t *testing.T) {
	app := newTestApp(t)
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if !ok || apps == nil {
		t.Fatal("dashboard apps missing")
	}
	raw, ok := (*apps)[AppTileKey]
	if !ok {
		t.Fatalf("missing %s app tile", AppTileKey)
	}
	tile, ok := raw.(dashboard.AppTile)
	if !ok {
		t.Fatalf("expected dashboard.AppTile, got %T", raw)
	}
	if _, _, ok := webcomponents.IconSVG(tile.Icon); !ok {
		t.Fatalf("app tile icon %q is not a valid Tabler icon", tile.Icon)
	}
}

func TestEmployeeCreatedHooksOrdering(t *testing.T) {
	app := &core.App{}
	SeedExtensions(app)
	RegisterEmployeeCreatedHook(app, EmployeeCreatedHook{Key: "b", Order: 20})
	RegisterEmployeeCreatedHook(app, EmployeeCreatedHook{Key: "a", Order: 20})
	RegisterEmployeeCreatedHook(app, EmployeeCreatedHook{Key: "first", Order: 5})

	got := EmployeeCreatedHooks(app)
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	want := []string{"first", "a", "b"}
	for i, w := range want {
		if got[i].Key != w {
			t.Fatalf("hook[%d].Key = %q, want %q", i, got[i].Key, w)
		}
	}
}
