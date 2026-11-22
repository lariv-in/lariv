package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/spf13/cobra"
)

type ProvideCommandsPhase struct{}

func (ProvideCommandsPhase) Begin(app *core.App) error {
	app.SetItem(&map[string]*cobra.Command{}, "commands")
	return nil
}

func (ProvideCommandsPhase) End(app *core.App) error {
	delete(*app, "commands")
	return nil
}
