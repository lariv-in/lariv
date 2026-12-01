package lib

import (
	"github.com/lariv-in/lariv/core"
)

type ProvideRoutesPhase struct{}

func (ProvideRoutesPhase) Begin(app *core.App) error {
	routes_map := make(map[string]core.AppGetter[Route])
	(*app)["routes"] = &routes_map
	return nil
}

func (ProvideRoutesPhase) End(app *core.App) error {
	delete(*app, "routes")
	return nil
}

type ProvideHTMLFragsPhase struct{}

func (ProvideHTMLFragsPhase) Begin(app *core.App) error {
	app.SetItem(&map[string]HTMLFrag{}, "html_frags")
	return nil
}

func (ProvideHTMLFragsPhase) End(app *core.App) error {
	delete(*app, "html_frags")
	return nil
}
