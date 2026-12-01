package lib

import (
	"github.com/lariv-in/lariv/core"
)

type ProvidePgDBPhase struct{}

func (ProvidePgDBPhase) Begin(app *core.App) error {
	app.SetItem(&map[string]any{}, BusNamespace, PrepareConnKey)
	return nil
}

func (ProvidePgDBPhase) End(app *core.App) error {
	delete(*app, BusNamespace)
	return nil
}
