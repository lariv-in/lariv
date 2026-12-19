package lib

import (
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers config defaults, the lazy blob store holder, the VNode model, bus services,
// schema migrations, routes, the launchpad tile, and HTML fragments. The blob store is built
// lazily on first use from config.filesystem, after config.toml has been decoded.
func Install(app *core.App) error {
	cfg := defaultFilesystemConfig()
	app.SetItem(cfg, "config", "filesystem")
	app.SetItem(&storeHolder{cfg: cfg}, busNamespace, busStore)
	installModel(app)
	installServices(app)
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
