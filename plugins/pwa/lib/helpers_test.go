package lib

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func newTestApp(t *testing.T, initialCfg *PwaConfigSet) (*core.App, *http.ServeMux) {
	t.Helper()
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&map[string]any{}, "config")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	webcomponents.SeedTopbarButtons(app)
	webcomponents.SeedHeadNodes(app)
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	SeedExtensions(app)
	if err := RegisterComponents(app); err != nil {
		t.Fatalf("RegisterComponents: %v", err)
	}
	if initialCfg != nil {
		app.SetItem(initialCfg, "config", busNamespace)
	}
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		t.Fatal("routes missing from bus")
	}
	mux := http.NewServeMux()
	for name, getter := range *routes {
		route, err := getter(app)
		if err != nil {
			t.Fatalf("resolve route %s: %v", name, err)
		}
		mux.Handle(fmt.Sprintf("%s %s", route.Method, route.Path), route.Handler)
	}
	return app, mux
}
