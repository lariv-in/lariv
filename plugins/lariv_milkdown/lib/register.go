package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterMilkdownRoutePhase mounts GET /milkdown/{file...}.
type RegisterMilkdownRoutePhase struct{}

// Begin mounts the embedded Milkdown CSS asset route on app.
func (RegisterMilkdownRoutePhase) Begin(app *core.App) error {
	return RegisterRoutes(app)
}

// End is a no-op because the mounted route persists for the lifetime of the server.
func (RegisterMilkdownRoutePhase) End(app *core.App) error {
	return nil
}
