package main

import (
	"github.com/lariv-in/lariv/core"
	commandslib "github.com/lariv-in/lariv/plugins/commands/lib"
	"github.com/spf13/cobra"
)

type RegisterServeCommandPhase struct{}

func (RegisterServeCommandPhase) Begin(app *core.App) error {
	return commandslib.Register(app, &cobra.Command{
		Use:   "serve",
		Short: "Start the HTTP server",
		RunE: func(cmd *cobra.Command, args []string) error {
			return serve(app)
		},
	})
}

func (RegisterServeCommandPhase) End(app *core.App) error {
	return nil
}
