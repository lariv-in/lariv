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
	migrations := map[string][]migration.Migration{}
	app.SetItem(&migrations, "migrations")
	commands := map[string]*cobra.Command{}
	app.SetItem(&commands, "commands")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

func handlerFor(t *testing.T, app *core.App, method, path string) http.Handler {
	t.Helper()
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		t.Fatal("routes missing")
	}
	getter, ok := (*routes)[routeName(method, path)]
	if !ok {
		t.Fatalf("missing route %s %s", method, path)
	}
	route, err := getter(app)
	if err != nil {
		t.Fatal(err)
	}
	if route.Method != method || route.Path != path || route.Handler == nil {
		t.Fatalf("route %s %s = %#v", method, path, route)
	}
	return route.Handler
}
