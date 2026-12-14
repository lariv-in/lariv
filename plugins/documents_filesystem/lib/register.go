package lib

import "github.com/lariv-in/lariv/core"

// RegisterPhase patches the documents Lua environment and tooltip with read-only filesystem access.
type RegisterPhase struct{}

func (RegisterPhase) Begin(app *core.App) error {
	return Install(app)
}

func (RegisterPhase) End(app *core.App) error {
	return nil
}
