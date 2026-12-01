package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase adds the permission button to the topbar.
type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
