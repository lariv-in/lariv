package lib

import (
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// routedApp returns an app whose routes map holds the web_components routes, as the register phase mounts them.
func routedApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(&map[string]Component{}, "web_components")
	if err := RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	return app
}

// mustScriptPath returns ScriptPath for c, failing the test on error.
func mustScriptPath(t *testing.T, app *core.App, c Component) string {
	t.Helper()
	path, err := ScriptPath(app, c)
	if err != nil {
		t.Fatalf("ScriptPath: %v", err)
	}
	return path
}
