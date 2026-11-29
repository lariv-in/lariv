package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
)

// Install registers the transacting party model, migrations, bus services, fragments, and routes.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installModel(app)
	if err := installMigration(app); err != nil {
		return err
	}
	installServices(app)
	if err := installFragments(app); err != nil {
		return err
	}
	return installRoutes(app)
}
