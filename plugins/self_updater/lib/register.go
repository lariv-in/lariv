package lib

import "github.com/lariv-in/lariv/core"

// RegisterPhase installs the self-updater config slot and the update route.
type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
