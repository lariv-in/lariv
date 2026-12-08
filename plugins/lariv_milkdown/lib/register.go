package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterMilkdownRoutePhase mounts GET /milkdown/{file...}.
type RegisterMilkdownRoutePhase struct{}

func (RegisterMilkdownRoutePhase) Begin(app *core.App) error {
	return RegisterRoutes(app)
}

func (RegisterMilkdownRoutePhase) End(app *core.App) error {
	return nil
}
