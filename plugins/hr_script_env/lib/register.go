package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs HR script_env bindings and HITL actions onto the App bus.
type RegisterPhase struct{}

// Begin delegates to Install to register contextual Lua bindings and HITL tools.
func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

// End is a no-op; script_env owns the underlying registries.
func (RegisterPhase) End(app *core.App) error {
	return nil
}
