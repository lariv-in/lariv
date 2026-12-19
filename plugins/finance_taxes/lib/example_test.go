package lib_test

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	taxeslib "github.com/lariv-in/lariv/plugins/finance_taxes/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExampleGetPlugin() {
	p := taxeslib.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("register:", p.Register[0].Name)
	// Output:
	// name: lariv.finance_taxes
	// version: v0.0.1
	// fingerprint: 9559bb24-fe18-4ee4-a0a2-2c912eb1f31a
	// dependencies: 11
	// register: lariv.finance_taxes.register
}

func ExampleParseTaxKind() {
	levied, err1 := taxeslib.ParseTaxKind("  LEVIED ")
	withholding, err2 := taxeslib.ParseTaxKind("withholding")
	_, err3 := taxeslib.ParseTaxKind("vat")

	pct, _ := formula.ParseDecimal("18")
	t := taxeslib.Tax{Name: "Service Tax", Percentage: pct, TaxType: levied}

	fmt.Println("levied:", levied, err1)
	fmt.Println("withholding:", withholding, err2)
	fmt.Println("invalid:", err3)
	fmt.Println("label:", t.Label())
	// Output:
	// levied: levied <nil>
	// withholding: withholding <nil>
	// invalid: invalid tax type "vat"
	// label: Service Tax (18%)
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

	err := taxeslib.Install(app)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
	model, hasModel := app.GetItem[*pgdb.Model]("models", "finance_taxes", "tax")
	sidebar, _ := app.GetItem[financeaccounts.SidebarItem]("finance_accounts", "sidebar_items", "taxes")
	addon, _ := app.GetItem[financeaccounts.PreferencesAddon]("finance_accounts", "preferences_addons", "finance-taxes")
	tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.finance_taxes")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(*routes))
	fmt.Println("fragments:", len(*frags))
	fmt.Println("model:", hasModel, model.Schema+"."+model.Table)
	fmt.Println("sidebar:", sidebar.Key, sidebar.Label, sidebar.Order, sidebar.External)
	fmt.Println("addon:", addon.ID, addon.Title, addon.Order)
	fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Type == dashboard.PluginTypeAddon)
	fmt.Println("allow admin/superuser:",
		userslib.Allowed(app, taxeslib.AllowAccess, userslib.RoleAdmin),
		userslib.Allowed(app, taxeslib.AllowAccess, userslib.RoleSuperuser))
	// Output:
	// err: <nil>
	// routes: 30
	// fragments: 3
	// model: true finance_taxes.taxes
	// sidebar: taxes Taxes 70 true
	// addon: finance-taxes Taxes 70
	// tile: lariv.finance_taxes Finance taxes true
	// allow admin/superuser: false true
}
