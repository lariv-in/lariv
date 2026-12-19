package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	"github.com/spf13/cobra"
)

// RunCommandsPhase builds the root "lariv" Cobra command from all subcommands
// registered under ("commands") and executes it.
type RunCommandsPhase struct{}

// Begin constructs the root Cobra command, adds every registered subcommand,
// and calls Execute. It returns an error if ("commands") is missing from app.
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

// End is a no-op; ProvideCommandsPhase.End deletes the ("commands") registry.
func (RunCommandsPhase) End(app *core.App) error {
	return nil
}
