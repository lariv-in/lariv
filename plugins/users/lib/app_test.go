package lib

import (
	"net/http"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
	"github.com/spf13/cobra"
)

func newTestApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	app.SetItem(&map[string]any{}, "config")
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	registry := migration.Registry{}
	app.SetItem(&registry, "migrations")
	commands := map[string]*cobra.Command{}
	app.SetItem(&commands, "commands")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

// handlerFor returns the handler the http server would serve for the users route named name.
func handlerFor(t *testing.T, app *core.App, name string) http.Handler {
	t.Helper()
	key, err := httplib.Key(app, routeOwner, name)
	if err != nil {
		t.Fatal(err)
	}
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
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
	if route.Handler == nil {
		t.Fatalf("route %s has no handler", key)
	}
	return route.Handler
}

// pathOf returns the path of the users route named name, filling its placeholders with values.
func pathOf(t *testing.T, app *core.App, name string, values ...string) string {
	t.Helper()
	path, err := httplib.Path(app, routeOwner, name, values...)
	if err != nil {
		t.Fatal(err)
	}
	return path
}
