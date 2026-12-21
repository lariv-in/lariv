package lib

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	cmdlib "github.com/lariv-in/lariv/plugins/commands/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	"github.com/spf13/cobra"
)

func installCLI(app *core.App) error {
	cmd := &cobra.Command{
		Use:   "mdbook-build",
		Short: "Rebuild and publish the mdBook configured in preferences",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx := context.Background()
			prefs, err := loadPreferences(ctx, app)
			if err != nil {
				return err
			}
			outcome, err := Publish(ctx, app, prefs, usersLib.Actor{Superuser: true})
			if err != nil {
				return err
			}
			switch outcome.Kind {
			case OutcomeMissingSource:
				fmt.Printf("mdbook: source directory %d not found\n", prefs.SourceVNodeID)
			case OutcomeMissingSummary:
				fmt.Printf("mdbook: %s is missing %s\n", outcome.Source, outcome.Relative)
			case OutcomePublished:
				fmt.Printf("mdbook: published %d files at %s\n", outcome.Files, outcome.Prefix)
			}
			return nil
		},
	}
	return cmdlib.Register(app, cmd)
}
