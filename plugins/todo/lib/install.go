package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers the todo models, migration, hub, fragments, routes, and dashboard tile.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installModels(app)
	if err := installMigration(app); err != nil {
		return err
	}
	app.SetItem(NewHub(), "todo", "hub")
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	return installAppTile(app)
}

func installAppTile(app *core.App) error {
	key, err := httplib.Key(app, routeOwner, nameList)
	if err != nil {
		return err
	}
	app.SetItem(dashboard.AppTile{
		Key:         "p_todo",
		VerboseName: "ToDo",
		Route:       key,
		Icon:        "circle-check",
		Type:        dashboard.PluginTypeApp,
		Roles:       []string{usersLib.RoleUnassigned, usersLib.RoleAdmin},
	}, "dashboard", "apps", "p_todo")
	return nil
}
