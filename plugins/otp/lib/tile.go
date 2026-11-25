package lib

import (
	"errors"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// installTile lists the OTP preferences page on the dashboard launchpad. Roles is left
// empty, so only a superuser sees the tile, matching the preferences route.
func installTile(app *core.App) error {
	apps, ok := app.GetItem[*map[string]any]("dashboard", "apps")
	if !ok || apps == nil {
		return errors.New("dashboard apps not found in the app bus; is lariv.dashboard installed?")
	}
	key, err := httplib.Key(app, routeOwner, namePrefsGet)
	if err != nil {
		return err
	}
	app.SetItem(dashboard.AppTile{
		Key:         "lariv.otp",
		VerboseName: "OTP Preferences",
		Route:       key,
		Icon:        "key",
		Type:        dashboard.PluginTypeApp,
	}, "dashboard", "apps", "lariv.otp")
	return nil
}
