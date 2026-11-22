package main

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	"github.com/spf13/cobra"
)

type RunCommandsPhase struct{}

func (RunCommandsPhase) Begin(app *core.App) error {
	commands, ok := app.GetItem[*map[string]*cobra.Command]("commands")
	if !ok {
		return errors.New("commands not found in the app bus; is lariv.commands installed?")
	}

	root := &cobra.Command{
		Use:   "lariv",
		Short: "Lariv web framework",
	}
	for _, cmd := range *commands {
		root.AddCommand(cmd)
	}
	return root.Execute()
}

func (RunCommandsPhase) End(app *core.App) error {
	return nil
}
