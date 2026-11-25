package lib

import (
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// newTestApp builds the bus the way web_components and this plugin's Provide phase would.
func newTestApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	app.SetItem(&map[string]any{}, BusNamespace, LanguagesKey)
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	if err := RegisterComponents(app); err != nil {
		t.Fatalf("RegisterComponents: %v", err)
	}
	return app
}

func registry(t *testing.T, app *core.App) webcomponents.Registry {
	t.Helper()
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	return reg
}
