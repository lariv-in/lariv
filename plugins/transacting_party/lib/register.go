package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs the transacting party model, migration, services, fragments, and routes.
type RegisterPhase struct{}

// Begin delegates registration to Install.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; transacting_party holds no background resources requiring shutdown.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
