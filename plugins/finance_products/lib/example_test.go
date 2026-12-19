package lib_test

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	productslib "github.com/lariv-in/lariv/plugins/finance_products/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExampleGetPlugin() {
	p := productslib.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("register:", p.Register[0].Name)
	// Output:
	// name: lariv.finance_products
	// version: v0.0.1
	// fingerprint: 32987a82-435d-4899-8d88-5c2e41fe37a4
	// dependencies: 12
	// register: lariv.finance_products.register
}

func ExampleParseProductKind() {
	blank, err1 := productslib.ParseProductKind("")
	services, err2 := productslib.ParseProductKind("  SERVICES ")
	_, err3 := productslib.ParseProductKind("bundle")

	fmt.Println("blank:", blank, err1)
	fmt.Println("services:", services, err2)
	fmt.Println("invalid:", err3)
	// Output:
	// blank: Goods <nil>
	// services: Services <nil>
	// invalid: invalid product kind "bundle"
}

func ExampleInstall() {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_accounts", "preferences_addons")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)

	err := productslib.Install(app)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
	model, hasModel := app.GetItem[*pgdb.Model]("models", "finance_products", "product")
	sidebar, _ := app.GetItem[financeaccounts.SidebarItem]("finance_accounts", "sidebar_items", "products")
	addon, _ := app.GetItem[financeaccounts.PreferencesAddon]("finance_accounts", "preferences_addons", "finance-products")
	tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.finance_products")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(*routes))
	fmt.Println("fragments:", len(*frags))
	fmt.Println("model:", hasModel, model.Schema+"."+model.Table)
	fmt.Println("sidebar:", sidebar.Key, sidebar.Label, sidebar.Order, sidebar.External)
	fmt.Println("addon:", addon.ID, addon.Title, addon.Order)
	fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Type == dashboard.PluginTypeAddon)
	fmt.Println("allow admin/superuser:",
		userslib.Allowed(app, productslib.AllowAccess, userslib.RoleAdmin),
		userslib.Allowed(app, productslib.AllowAccess, userslib.RoleSuperuser))
	// Output:
	// err: <nil>
	// routes: 26
	// fragments: 3
	// model: true finance_products.products
	// sidebar: products Products 60 true
	// addon: finance-products Products 60
	// tile: lariv.finance_products Finance products true
	// allow admin/superuser: false true
}
