package main

import (
	"github.com/lariv-in/lariv/core"
	typstlib "github.com/lariv-in/lariv/plugins/lariv_typst/lib"
)

// RegisterTypstRoutePhase mounts GET /typst/{file...} for the embedded WASM and fonts.
type RegisterTypstRoutePhase struct{}

func (RegisterTypstRoutePhase) Begin(app *core.App) error {
	return typstlib.RegisterRoutes(app)
}

func (RegisterTypstRoutePhase) End(app *core.App) error {
	return nil
}
