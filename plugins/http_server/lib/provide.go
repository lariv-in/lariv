package lib

import (
	"github.com/lariv-in/lariv/core"
)

// ProvideRoutesPhase initializes the shared route registry on the bus at "routes".
type ProvideRoutesPhase struct{}

// Begin stores an empty *map[string]core.AppGetter[Route] at ("routes").
func (ProvideRoutesPhase) Begin(app *core.App) error {
	routes_map := make(map[string]core.AppGetter[Route])
	(*app)["routes"] = &routes_map
	return nil
}

// End removes "routes" from the app bus.
func (ProvideRoutesPhase) End(app *core.App) error {
	delete(*app, "routes")
	return nil
}

// ProvideHTMLFragsPhase initializes the shared HTML fragment registry on the bus at "html_frags".
type ProvideHTMLFragsPhase struct{}

// Begin stores an empty *map[string]HTMLFrag at ("html_frags").
func (ProvideHTMLFragsPhase) Begin(app *core.App) error {
	app.SetItem(&map[string]HTMLFrag{}, "html_frags")
	return nil
}

// End removes "html_frags" from the app bus.
func (ProvideHTMLFragsPhase) End(app *core.App) error {
	delete(*app, "html_frags")
	return nil
}
