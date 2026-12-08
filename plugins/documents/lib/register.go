package lib

import "github.com/lariv-in/lariv/core"

// RegisterPhase installs the documents models, migrations, web components, routes, and dashboard tile.
type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
