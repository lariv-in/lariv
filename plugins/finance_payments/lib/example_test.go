package lib_test

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	paylib "github.com/lariv-in/lariv/plugins/finance_payments/lib"
	financeparties "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExampleGetPlugin() {
	p := paylib.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("provide:", len(p.Provide))
	fmt.Println("register:", p.Register[0].Name)
	fmt.Println("register phase deps:", len(p.Register[0].Dependencies))

	// Output:
	// name: lariv.finance_payments
	// version: v0.0.1
	// fingerprint: bc83ea11-b0e2-45fb-83bc-40abb6a4b81b
	// dependencies: 14
	// provide: 0
	// register: lariv.finance_payments.register
	// register phase deps: 18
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
	app.SetItem(&map[string]any{}, "finance_transacting_parties", "sidebar_items")
	app.SetItem(&map[string]any{}, "finance_transacting_parties", "journal_sections")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)

	err := paylib.Install(app)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
	model, hasModel := app.GetItem[*pgdb.Model]("models", "finance_payments", "payment")
	_, hasSuggest := app.GetItem[paylib.SuggestPaymentLinesFunc]("finance_payments", "services", "suggest_payment_lines")
	_, hasCreate := app.GetItem[paylib.CreatePaymentFunc]("finance_payments", "services", "create_payment")
	_, hasGet := app.GetItem[paylib.GetPaymentFunc]("finance_payments", "services", "get_payment")
	_, hasList := app.GetItem[paylib.ListCustomerPaymentsFunc]("finance_payments", "services", "list_customer_payments")
	_, hasStmt := app.GetItem[financeparties.StatementEntriesFunc]("finance_payments", "services", "statement_entries")
	sidebar, _ := app.GetItem[financeaccounts.SidebarItem]("finance_accounts", "sidebar_items", "payments")
	partyLink, _ := app.GetItem[financeparties.TransactingPartySidebarLink]("finance_transacting_parties", "sidebar_items", "payments")
	journalSec, _ := app.GetItem[financeparties.JournalSection]("finance_transacting_parties", "journal_sections", "payments")
	sd, _ := app.GetItem[financeaccounts.SourceDocHandler]("finance_accounts", "source_docs", paylib.PaymentSourceDocType)
	tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.finance_payments")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(*routes))
	fmt.Println("fragments:", len(*frags))
	fmt.Println("model:", hasModel, model.Schema+"."+model.Table)
	fmt.Println("services:", hasSuggest, hasCreate, hasGet, hasList, hasStmt)
	fmt.Println("sidebar:", sidebar.Key, sidebar.Order, sidebar.External)
	fmt.Println("party:", partyLink.Key, partyLink.Order, journalSec.Key, journalSec.Order)
	fmt.Println("source_doc:", sd.Type, sd.DisplayName)
	fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Type == dashboard.PluginTypeAddon)
	fmt.Println("access admin/superuser:",
		userslib.Allowed(app, paylib.AllowAccess, userslib.RoleAdmin),
		userslib.Allowed(app, paylib.AllowAccess, userslib.RoleSuperuser))

	// Output:
	// err: <nil>
	// routes: 22
	// fragments: 3
	// model: true finance_payments.payments
	// services: true true true true true
	// sidebar: payments 120 true
	// party: payments 80 payments 80
	// source_doc: p_finance_payments.Payment Payment
	// tile: lariv.finance_payments Finance payments cash true
	// access admin/superuser: false true
}
