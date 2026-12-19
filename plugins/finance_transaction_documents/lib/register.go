package lib

import "github.com/lariv-in/lariv/core"

// RegisterPhase installs migrations, models, addons, and Lua defaults patches.
type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
