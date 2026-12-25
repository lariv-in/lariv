package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs address and pin code bindings into script_env.
type RegisterPhase struct{}

// Begin calls Install to register address CRUD and read-only pin code bindings
// in script_env and the HITL-gated delete_address binding in script_env.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; registered bindings remain in script_env.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
