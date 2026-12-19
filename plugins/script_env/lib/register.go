package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs the script registry and its bus services during Register.
type RegisterPhase struct{}

// Begin creates the Registry and publishes it and its services via Install.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op because script_env holds no external resources.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
