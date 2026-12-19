package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs website route bindings into script_env.
type RegisterPhase struct{}

// Begin calls Install to register website route script bindings and the
// delete_website_route HITL binding.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; registered bindings remain in script_env.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
