package lib

import (
	"github.com/lariv-in/lariv/core"
)

type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	return RegisterComponents(app)
}

func (ProvidePhase) End(app *core.App) error {
	delete(*app, "filesystem_sync_archive")
	return nil
}
