package lib

import (
	"github.com/lariv-in/lariv/core"
	commandslib "github.com/lariv-in/lariv/plugins/commands/lib"
	"github.com/spf13/cobra"
)

// RegisterServeCommandPhase adds the `serve` subcommand to lariv.commands.
type RegisterServeCommandPhase struct{}

// Begin registers the `serve` cobra command, which invokes serve(app).
func (RegisterServeCommandPhase) Begin(app *core.App) error {
	return commandslib.Register(app, &cobra.Command{
		Use:   "serve",
		Short: "Start the HTTP server",
		RunE: func(cmd *cobra.Command, args []string) error {
			return serve(app)
		},
	})
}

// End is a no-op.
func (RegisterServeCommandPhase) End(app *core.App) error {
	return nil
}
