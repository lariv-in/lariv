package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install seeds default TasksConfig when absent and registers tasks models,
// migrations, HTML fragments, HTTP routes, allowlists, the dashboard app tile,
// Web Push head/service-worker hooks, and the serve-startup periodic worker.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if _, ok := app.GetItem[*TasksConfig]("config", "tasks"); !ok {
		app.SetItem(&TasksConfig{}, "config", "tasks")
	}
	if err := installModels(app); err != nil {
		return err
	}
	if err := installMigration(app); err != nil {
		return err
	}
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	if err := installAppTile(app); err != nil {
		return err
	}
	if err := installPush(app); err != nil {
		return err
	}
	installWorker(app)
	return nil
}

func installAppTile(app *core.App) error {
	key, err := httplib.Key(app, routeOwner, nameTaskList)
	if err != nil {
		return err
	}
	app.SetItem(dashboard.AppTile{
		Key:         "p_tasks",
		VerboseName: "Tasks",
		Route:       key,
		Icon:        "clipboard-list",
		Type:        dashboard.PluginTypeApp,
		Roles:       []string{usersLib.RoleAdmin},
	}, "dashboard", "apps", "p_tasks")
	return nil
}
