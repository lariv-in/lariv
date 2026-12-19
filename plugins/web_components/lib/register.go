package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterWebComponentsRoutePhase mounts the component, icon, and MapLibre HTTP routes.
type RegisterWebComponentsRoutePhase struct{}

// Begin registers the web_components HTTP routes on app via RegisterRoutes.
func (RegisterWebComponentsRoutePhase) Begin(app *core.App) error {
	return RegisterRoutes(app)
}

// End is a no-op; route teardown is handled by http_server.
func (RegisterWebComponentsRoutePhase) End(app *core.App) error {
	return nil
}
