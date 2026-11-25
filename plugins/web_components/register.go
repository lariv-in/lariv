package main

import (
	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type RegisterWebComponentsRoutePhase struct{}

func (RegisterWebComponentsRoutePhase) Begin(app *core.App) error {
	return webcomponents.RegisterRoutes(app)
}

func (RegisterWebComponentsRoutePhase) End(app *core.App) error {
	return nil
}
