package lib

import (
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// registerRoutes runs the route phase, which the component phase depends on for asset URLs.
func registerRoutes(t *testing.T, app *core.App) {
	t.Helper()
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	if err := (RegisterMilkdownRoutePhase{}).Begin(app); err != nil {
		t.Fatalf("route Begin: %v", err)
	}
}

func TestRegisterMilkdownComponent(t *testing.T) {
	t.Parallel()
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	registerRoutes(t, app)

	if err := (RegisterMilkdownComponentPhase{}).Begin(app); err != nil {
		t.Fatalf("Begin: %v", err)
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	c, ok := reg[Tag]
	if !ok {
		t.Fatalf("%s not registered", Tag)
	}
	if c.Version == "" {
		t.Fatal("component version was not set")
	}
	crepe, ok := reg[CrepeTag]
	if !ok {
		t.Fatalf("%s not registered", CrepeTag)
	}
	if crepe.Version == "" {
		t.Fatal("crepe component version was not set")
	}
}

func TestRegisterMilkdownComponentFailsWithoutWebComponents(t *testing.T) {
	t.Parallel()
	app := &core.App{}
	registerRoutes(t, app)
	if err := (RegisterMilkdownComponentPhase{}).Begin(app); err == nil {
		t.Fatal("expected an error when lariv.web_components is missing")
	}
}

func TestRegisterMilkdownComponentFailsWithoutAssetRoute(t *testing.T) {
	t.Parallel()
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	if err := (RegisterMilkdownComponentPhase{}).Begin(app); err == nil {
		t.Fatal("expected an error when the asset route is not registered")
	}
}

func TestRegisterMountsMilkdownRoute(t *testing.T) {
	t.Parallel()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	if err := (RegisterMilkdownRoutePhase{}).Begin(app); err != nil {
		t.Fatalf("Begin: %v", err)
	}
	if _, ok := routes["GET /milkdown/{file...}"]; !ok {
		t.Fatal("GET /milkdown/{file...} not registered")
	}
}
