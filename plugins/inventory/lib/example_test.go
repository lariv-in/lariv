package lib_test

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	invlib "github.com/lariv-in/lariv/plugins/inventory/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleGetPlugin() {
	p := invlib.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("provide:", p.Provide[0].Name)
	fmt.Println("register:", p.Register[0].Name)

	// Output:
	// name: lariv.inventory
	// version: v0.0.1
	// fingerprint: 0c29c0e8-890a-4980-9c0c-4aeb4567165e
	// dependencies: 15
	// provide: lariv.inventory.provide
	// register: lariv.inventory.register
}

func ExampleRegisterComponents() {
	app := &core.App{}
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")

	err := (invlib.ProvidePhase{}).Begin(app)
	reg, _ := app.GetItem[*map[string]webcomponents.Component]("web_components")
	_, hasEditor := (*reg)["lariv-input-movement-lines"]
	fmt.Println("err:", err)
	fmt.Println("registered:", hasEditor)

	// Output:
	// err: <nil>
	// registered: true
}

func ExampleInstall() {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)

	err := invlib.Install(app)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
	stockModel, hasStock := app.GetItem[*pgdb.Model]("models", "inventory", "stock")
	tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "p_inventory")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(*routes))
	fmt.Println("fragments:", len(*frags))
	fmt.Println("stock model:", hasStock, stockModel.Table)
	fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Route)
	fmt.Println("view admin/unassigned:",
		userslib.Allowed(app, invlib.AllowView, userslib.RoleAdmin),
		userslib.Allowed(app, invlib.AllowView, userslib.RoleUnassigned))
	fmt.Println("mutate admin/unassigned:",
		userslib.Allowed(app, invlib.AllowMutate, userslib.RoleAdmin),
		userslib.Allowed(app, invlib.AllowMutate, userslib.RoleUnassigned))

	// Output:
	// err: <nil>
	// routes: 88
	// fragments: 3
	// stock model: true inventory_stocks
	// tile: p_inventory Inventory cube GET /dashboard/inventory
	// view admin/unassigned: true false
	// mutate admin/unassigned: true false
}

func ExampleQtyLine() {
	inQty, _ := formula.ParseDecimal("10.5")
	outQty, _ := formula.ParseDecimal("250")
	lines := []invlib.QtyLine{
		{Sign: invlib.QtyAdd, Qty: inQty, QtyUnit: "kg", QtyType: string(formula.TypeWeight)},
		{Sign: invlib.QtySubtract, Qty: outQty, QtyUnit: "g", QtyType: string(formula.TypeWeight)},
	}
	for _, line := range lines {
		fmt.Printf("sign=%d qty=%s %s (%s)\n", line.Sign, line.Qty, line.QtyUnit, line.QtyType)
	}

	// Output:
	// sign=0 qty=10.5 kg (weight)
	// sign=1 qty=250 g (weight)
}
