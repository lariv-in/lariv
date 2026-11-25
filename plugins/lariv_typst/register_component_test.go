package main

import (
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	typstlib "github.com/lariv-in/lariv/plugins/lariv_typst/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// registerRoutes runs the route phase, which the component phase depends on for asset URLs.
func registerRoutes(t *testing.T, app *core.App) {
	t.Helper()
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	if err := (RegisterTypstRoutePhase{}).Begin(app); err != nil {
		t.Fatalf("route Begin: %v", err)
	}
}

func TestRegisterTypstComponent(t *testing.T) {
	t.Parallel()
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	registerRoutes(t, app)

	if err := (RegisterTypstComponentPhase{}).Begin(app); err != nil {
		t.Fatalf("Begin: %v", err)
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	c, ok := reg[typstlib.Tag]
	if !ok {
		t.Fatalf("%s not registered", typstlib.Tag)
	}
	if c.Version == "" {
		t.Fatal("component version was not set")
	}
}

func TestRegisterTypstComponentFailsWithoutWebComponents(t *testing.T) {
	t.Parallel()
	app := &core.App{}
	registerRoutes(t, app)
	if err := (RegisterTypstComponentPhase{}).Begin(app); err == nil {
		t.Fatal("expected an error when lariv.web_components is missing")
	}
}

func TestRegisterTypstComponentFailsWithoutAssetRoute(t *testing.T) {
	t.Parallel()
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	if err := (RegisterTypstComponentPhase{}).Begin(app); err == nil {
		t.Fatal("expected an error when the asset route is not registered")
	}
}

func TestRegisterMountsTypstRoute(t *testing.T) {
	t.Parallel()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	if err := (RegisterTypstRoutePhase{}).Begin(app); err != nil {
		t.Fatalf("Begin: %v", err)
	}
	if _, ok := routes["GET /typst/{file...}"]; !ok {
		t.Fatal("GET /typst/{file...} not registered")
	}
}
