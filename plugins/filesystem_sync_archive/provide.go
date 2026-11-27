package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem_sync_archive/lib"
)

type ProvidePhase struct{}

func (ProvidePhase) Begin(app *core.App) error {
	return lib.RegisterComponents(app)
}

func (ProvidePhase) End(app *core.App) error {
	delete(*app, "filesystem_sync_archive")
	return nil
}
