package lib

import (
	"github.com/lariv-in/lariv/core"
)

// RegisterPhase implements core.PhaseInterface for the lariv.finance_creditnotes register stage.
type RegisterPhase struct{}

// Begin installs models, migrations, services, HTML fragments, routes, Accounting add-ons, and dashboard metadata.
func (RegisterPhase) Begin(app *core.App) error { return Install(app) }

// End performs no teardown work.
func (RegisterPhase) End(app *core.App) error { return nil }
