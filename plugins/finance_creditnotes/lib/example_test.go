package lib_test

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	cnlib "github.com/lariv-in/lariv/plugins/finance_creditnotes/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExampleGetPlugin() {
	p := cnlib.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("provide:", len(p.Provide))
	fmt.Println("register:", p.Register[0].Name)
	fmt.Println("register phase deps:", len(p.Register[0].Dependencies))

	// Output:
	// name: lariv.finance_creditnotes
	// version: v0.0.1
	// fingerprint: 9a962de3-b7bc-41b4-b0d2-c56714353ef3
	// dependencies: 11
	// provide: 0
	// register: lariv.finance_creditnotes.register
	// register phase deps: 14
}

func ExampleInstall() {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_accounts", "preferences_addons")
	app.SetItem(&map[string]any{}, "finance_accounts", "source_docs")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)

	err := cnlib.Install(app)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
	model, hasModel := app.GetItem[*pgdb.Model]("models", "finance_creditnotes", "credit_note")
	_, hasCreate := app.GetItem[cnlib.CreateCreditNoteFunc]("finance_creditnotes", "services", "create_credit_note")
	sidebar, _ := app.GetItem[financeaccounts.SidebarItem]("finance_accounts", "sidebar_items", "credit-notes")
	sd, _ := app.GetItem[financeaccounts.SourceDocHandler]("finance_accounts", "source_docs", cnlib.CreditNoteSourceDocType)
	tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.finance_creditnotes")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(*routes))
	fmt.Println("fragments:", len(*frags))
	fmt.Println("model:", hasModel, model.Schema+"."+model.Table)
	fmt.Println("create_credit_note:", hasCreate)
	fmt.Println("sidebar:", sidebar.Key, sidebar.Order, sidebar.External)
	fmt.Println("source_doc:", sd.Type, sd.DisplayName)
	fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Type == dashboard.PluginTypeAddon)
	fmt.Println("access admin/superuser:",
		userslib.Allowed(app, cnlib.AllowAccess, userslib.RoleAdmin),
		userslib.Allowed(app, cnlib.AllowAccess, userslib.RoleSuperuser))

	// Output:
	// err: <nil>
	// routes: 8
	// fragments: 3
	// model: true finance_creditnotes.credit_notes
	// create_credit_note: true
	// sidebar: credit-notes 90 true
	// source_doc: p_finance_creditnotes.CreditNote Credit Note
	// tile: lariv.finance_creditnotes Finance credit notes file-minus true
	// access admin/superuser: false true
}
