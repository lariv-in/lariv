package lib

import (
	"github.com/lariv-in/lariv/core"
)

type RegisterWebComponentsRoutePhase struct{}

func (RegisterWebComponentsRoutePhase) Begin(app *core.App) error {
	return RegisterRoutes(app)
}

func (RegisterWebComponentsRoutePhase) End(app *core.App) error {
	return nil
}
