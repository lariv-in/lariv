package lib

import "github.com/lariv-in/lariv/core"

// RegisterPhase installs document bindings in script_env.
type RegisterPhase struct{}

// Begin calls Install to register document, tag, and template bindings in
// script_env and HITL-gated delete bindings in script_env.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; registered bindings remain in script_env.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
