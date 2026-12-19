package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase installs finance account bindings into script_env.
type RegisterPhase struct{}

// Begin calls Install to register the account_balance script binding and
// confirm_delete_journal_entry HITL binding.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End is a no-op; registered bindings remain in script_env.
func (RegisterPhase) End(app *core.App) error { return nil }
