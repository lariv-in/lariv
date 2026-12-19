package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs finance invoice bindings into script_env.
type RegisterPhase struct{}

// Begin calls Install to register invoice query bindings in script_env and
// HITL mutation bindings in script_env.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End is a no-op; registered bindings remain in script_env.
func (RegisterPhase) End(app *core.App) error { return nil }
