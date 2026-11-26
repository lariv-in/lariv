package lib

import (
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers config defaults, the schema migration, the launchpad tile, routes, and
// html fragments. The Run phase builds the blob store separately, after config is parsed.
func Install(app *core.App) error {
	cfg := defaultFilesystemConfig()
	app.SetItem(cfg, "config", "filesystem")
	app.SetItem(&storeHolder{cfg: cfg}, busNamespace, busStore)
	app.SetItem(newProgressHub(), busNamespace, busProgress)
	installModel(app)
	if err := installMigration(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	if err := installTile(app); err != nil {
		return err
	}
	return installFragments(app)
}

// installTile lists the filesystem on the launchpad. Admins see it, and superusers always do.
func installTile(app *core.App) error {
	key, err := httplib.Key(app, routeOwner, nameRoot)
	if err != nil {
		return err
	}
	tile := dashboard.AppTile{
		Key:         "lariv.filesystem",
		VerboseName: "Filesystem",
		Route:       key,
		Icon:        "folder",
		Type:        dashboard.PluginTypeApp,
		Roles:       []string{usersLib.RoleAdmin},
	}
	app.SetItem(tile, "dashboard", "apps", tile.Key)
	return nil
}
