package lib

import (
	"github.com/lariv-in/lariv/core"
	"github.com/spf13/cobra"
)

// ProvideCommandsPhase initializes the shared ("commands") Cobra registry on
// the App bus and removes it during teardown.
type ProvideCommandsPhase struct{}

// Begin stores an empty *map[string]*cobra.Command at ("commands").
func (ProvideCommandsPhase) Begin(app *core.App) error {
	app.SetItem(&map[string]*cobra.Command{}, "commands")
	return nil
}

// End deletes the ("commands") entry from the App bus.
func (ProvideCommandsPhase) End(app *core.App) error {
	delete(*app, "commands")
	return nil
}
