package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs the PWA plugin routes, head/topbar chrome, config defaults, and services.
type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
