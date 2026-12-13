package lib

import (
	"net/http"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func newTestApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	return app
}

func TestRegisterComponents(t *testing.T) {
	app := newTestApp(t)
	if err := RegisterComponents(app); err != nil {
		t.Fatalf("RegisterComponents: %v", err)
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	c, ok := reg[Tag]
	if !ok {
		t.Fatalf("component %q not registered", Tag)
	}
	if !strings.Contains(c.Source, Tag) {
		t.Fatalf("component source does not define %q", Tag)
	}
	if err := RegisterComponents(app); err == nil {
		t.Fatal("expected duplicate registration error")
	}
}

func TestJsonDiffScriptPathAndRoute(t *testing.T) {
	app := newTestApp(t)
	if err := RegisterComponents(app); err != nil {
		t.Fatalf("RegisterComponents: %v", err)
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	scriptPath, err := webcomponents.ScriptPath(app, reg[Tag])
	if err != nil {
		t.Fatalf("ScriptPath: %v", err)
	}
	if !strings.Contains(scriptPath, "/web-components/lariv-json-diff.js?v=") {
		t.Fatalf("unexpected ScriptPath: %q", scriptPath)
	}
	// Verify valid HTTP route registration for the component asset.
	if _, err := httplib.Path(app, "web_components", "component", Tag+".js"); err != nil {
		t.Fatalf("component route missing: %v", err)
	}
	_ = http.MethodGet
}
