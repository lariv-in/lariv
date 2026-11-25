package main

import (
	"github.com/lariv-in/lariv/core"
	filesystem "github.com/lariv-in/lariv/plugins/filesystem/lib"
)

// ProvideFilesystemPhase seeds the empty extension collections on the bus and registers the
// plugin's web components. Other plugins add sidebar entries and detail-header actions in their
// own Register phase. web_components runs its Provide first, because this plugin depends on it.
type ProvideFilesystemPhase struct{}

func (ProvideFilesystemPhase) Begin(app *core.App) error {
	filesystem.SeedExtensions(app)
	return filesystem.RegisterComponents(app)
}

func (ProvideFilesystemPhase) End(app *core.App) error {
	delete(*app, "filesystem")
	return nil
}
