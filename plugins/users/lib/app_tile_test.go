package lib

import (
	"testing"

	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
)

func TestUsersRegistersAppTile(t *testing.T) {
	app := newTestApp(t)
	tile, ok := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.users")
	if !ok {
		t.Fatal("users app tile missing from the dashboard catalog")
	}
	if tile.Route != "GET /users" || tile.Type != dashboard.PluginTypeApp || tile.VerboseName != "Users" {
		t.Fatalf("users tile = %+v", tile)
	}
}
