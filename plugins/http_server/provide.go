package main

import (
	"net/http"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/http_server/lib"
)

type ProvideRoutesPhase struct{}

func (ProvideRoutesPhase) Begin(app *core.App) error {
	routes_map := make(map[lib.Route]core.AppGetter[http.Handler])
	(*app)["routes"] = &routes_map
	return nil
}

func (ProvideRoutesPhase) End(app *core.App) error {
	delete(*app, "routes")
	return nil
}
