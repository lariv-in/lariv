package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs the finance products binding into script_env.
type RegisterPhase struct{}

// Begin calls Install to register get_product in script_env.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End is a no-op; the registered binding remains in script_env.
func (RegisterPhase) End(app *core.App) error { return nil }
