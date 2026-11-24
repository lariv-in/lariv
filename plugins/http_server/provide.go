package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/http_server/lib"
)

type ProvideRoutesPhase struct{}

func (ProvideRoutesPhase) Begin(app *core.App) error {
	routes_map := make(map[string]core.AppGetter[lib.Route])
	(*app)["routes"] = &routes_map
	return nil
}

func (ProvideRoutesPhase) End(app *core.App) error {
	delete(*app, "routes")
	return nil
}

type ProvideHTMLFragsPhase struct{}

func (ProvideHTMLFragsPhase) Begin(app *core.App) error {
	app.SetItem(&map[string]lib.HTMLFrag{}, "html_frags")
	return nil
}

func (ProvideHTMLFragsPhase) End(app *core.App) error {
	delete(*app, "html_frags")
	return nil
}
