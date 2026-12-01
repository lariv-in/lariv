package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterTypstRoutePhase mounts GET /typst/{file...} for the embedded WASM and fonts.
type RegisterTypstRoutePhase struct{}

func (RegisterTypstRoutePhase) Begin(app *core.App) error {
	return RegisterRoutes(app)
}

func (RegisterTypstRoutePhase) End(app *core.App) error {
	return nil
}
