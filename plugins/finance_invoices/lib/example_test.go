package lib_test

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	invlib "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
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
	// name: lariv.finance_invoices
	// version: v0.0.1
	// fingerprint: 0c5955d2-1cdc-471b-a94a-8f8c704d72c6
	// dependencies: 22
	// provide: lariv.finance_invoices.provide
	// register: lariv.finance_invoices.register
}

func ExampleSeedExtensions() {
	app := &core.App{}
	_ = (invlib.ProvidePhase{}).Begin(app)

	for _, name := range []string{"detail_menu_items", "transition_hooks", "pdf_extensions", "hub_addons", "form_addons"} {
		_, ok := app.GetItem[*map[string]any]("finance_invoices", name)
		fmt.Printf("%s: %v\n", name, ok)
	}

	// Output:
	// detail_menu_items: true
	// transition_hooks: true
	// pdf_extensions: true
	// hub_addons: true
	// form_addons: true
}

func ExampleInstall() {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)
	invlib.SeedExtensions(app)

	err := invlib.Install(app)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
	postedModel, hasPosted := app.GetItem[*pgdb.Model]("models", "finance_invoices", "posted")
	_, hasLoadRows := app.GetItem[invlib.LoadInvoiceRowsFunc]("finance_invoices", "services", "load_invoice_rows")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(*routes))
	fmt.Println("fragments:", len(*frags))
	fmt.Println("posted model:", hasPosted, postedModel.Table)
	fmt.Println("load_invoice_rows:", hasLoadRows)
	fmt.Println("access admin/superuser:",
		userslib.Allowed(app, invlib.AllowAccess, userslib.RoleAdmin),
		userslib.Allowed(app, invlib.AllowAccess, userslib.RoleSuperuser))

	// Output:
	// err: <nil>
	// routes: 132
	// fragments: 3
	// posted model: true posted_invoices
	// load_invoice_rows: true
	// access admin/superuser: false true
}

func ExampleInvoiceLogChrome() {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)
	invlib.SeedExtensions(app)
	_ = invlib.Install(app)

	chrome := invlib.InvoiceLogChrome(app, invlib.KindPosted, 12, "INV/25-26/0012")
	fmt.Println("label:", chrome.CrumbLabel)
	fmt.Println("list:", chrome.ListHref)
	fmt.Println("detail:", chrome.DetailHref)

	// Output:
	// label: INV/25-26/0012
	// list: /dashboard/finance-invoices/posted
	// detail: /dashboard/finance-invoices/posted/12
}
