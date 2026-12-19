package lib_test

import (
	"fmt"

	"github.com/lariv-in/lariv/core"
	dashboardlib "github.com/lariv-in/lariv/plugins/dashboard/lib"
)

func ExampleGrantTileRole() {
	app := &core.App{}
	_ = dashboardlib.ProvideAppsPhase{}.Begin(app)

	tile := dashboardlib.AppTile{
		Key:         "crm",
		VerboseName: "CRM",
		Route:       "GET /crm/leads",
		Icon:        "users",
		Type:        dashboardlib.PluginTypeApp,
		Roles:       []string{"sales"},
	}
	app.SetItem(tile, "dashboard", "apps", tile.Key)

	_ = dashboardlib.GrantTileRole(app, "crm", "manager")
	_ = dashboardlib.GrantTileRole(app, "crm", "sales") // duplicate is ignored

	updated, _ := app.GetItem[dashboardlib.AppTile]("dashboard", "apps", "crm")
	fmt.Println("roles:", updated.Roles)

	// Output:
	// roles: [sales manager]
}

func ExampleAppTile_roleRoutes() {
	tile := dashboardlib.AppTile{
		Key:         "import",
		VerboseName: "Import",
		Route:       "GET /import",
		Type:        dashboardlib.PluginTypeApp,
		Roles:       []string{"admin", "accountant"},
		RoleRoutes:  map[string]string{"accountant": "GET /import/export"},
	}
	fmt.Printf("type=%d default=%s accountant=%s\n",
		tile.Type, tile.Route, tile.RoleRoutes["accountant"])

	// Output:
	// type=1 default=GET /import accountant=GET /import/export
}
