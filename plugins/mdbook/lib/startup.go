package lib

import (
	"context"
	"log"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func installStartupHook(app *core.App) {
	httplib.RegisterServeStartup(app, func(a *core.App) error {
		ctx := context.Background()
		prefs, err := loadPreferences(ctx, a)
		if err != nil {
			return err
		}
		if !prefs.BuildOnServe {
			return nil
		}
		outcome, err := Publish(ctx, a, prefs, usersLib.Actor{Superuser: true})
		if err != nil {
			return err
		}
		switch outcome.Kind {
		case OutcomeMissingSource:
			log.Printf("mdbook: source directory %d not found; skipping build", prefs.SourceVNodeID)
		case OutcomeMissingSummary:
			log.Printf("mdbook: %s has no %s yet; skipping build", outcome.Source, outcome.Relative)
		case OutcomePublished:
			log.Printf("mdbook: site ready (%d files at %s)", outcome.Files, outcome.Prefix)
		}
		return nil
	})
}
