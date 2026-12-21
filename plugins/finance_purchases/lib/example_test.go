package lib_test

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	purchaselib "github.com/lariv-in/lariv/plugins/finance_purchases/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExampleGetPlugin() {
	p := purchaselib.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("provide:", p.Provide[0].Name)
	fmt.Println("register:", p.Register[0].Name)
	// Output:
	// name: lariv.finance_purchases
	// version: v0.0.1
	// fingerprint: 695a64db-1c3e-4a7d-8e02-ead58e788af0
	// dependencies: 20
	// provide: lariv.finance_purchases.provide
	// register: lariv.finance_purchases.register
}

func ExampleSeedExtensions() {
	app := &core.App{}
	_ = (purchaselib.ProvidePhase{}).Begin(app)

	for _, key := range []string{"draft_form_addons", "hub_filter_addons", "hub_table_addons", "pdf_context_addons"} {
		m, ok := app.GetItem[*map[string]any]("finance_purchases", key)
		fmt.Println(key+":", ok && m != nil)
	}
	// Output:
	// draft_form_addons: true
	// hub_filter_addons: true
	// hub_table_addons: true
	// pdf_context_addons: true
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
	purchaselib.SeedExtensions(app)

	err := purchaselib.Install(app)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
	draftModel, hasDraft := app.GetItem[*pgdb.Model]("models", "finance_purchases", "draft_purchase")
	postedSD, hasPostedSD := app.GetItem[financeaccounts.SourceDocHandler]("finance_accounts", "source_docs", purchaselib.PostedPurchaseSourceDocType)
	tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.finance_purchases")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(*routes))
	fmt.Println("fragments:", len(*frags))
	fmt.Println("draft model:", hasDraft, draftModel.Table)
	fmt.Println("posted source doc:", hasPostedSD, postedSD.DisplayName)
	fmt.Println("tile:", tile.Key, tile.Type == dashboard.PluginTypeAddon, tile.Icon)
	fmt.Println("access admin/superuser:",
		userslib.Allowed(app, purchaselib.AllowAccess, userslib.RoleAdmin),
		userslib.Allowed(app, purchaselib.AllowAccess, userslib.RoleSuperuser))
	// Output:
	// err: <nil>
	// routes: 66
	// fragments: 3
	// draft model: true draft_purchases
	// posted source doc: true Posted Purchase
	// tile: lariv.finance_purchases true shopping-cart
	// access admin/superuser: false true
}

func ExampleDraftPurchaseInput() {
	rate, _ := formula.ParseDecimal("1500.00")
	qty, _ := formula.ParseDecimal("2")
	in := purchaselib.DraftPurchaseInput{
		TransactingPartyID: 12,
		Number:             "BILL-42",
		References:         [][2]string{{"PO", "PO-100"}},
		Lines: []purchaselib.LineInput{
			{
				ProductName: "Cloud Hosting",
				Rate:        rate,
				Quantity:    qty,
				TaxIDs:      []int64{3},
				TaxRates:    map[int64]purchaselib.LineTaxRate{3: {Percentage: "18", TaxType: "levied"}},
			},
		},
	}
	fmt.Println("party:", in.TransactingPartyID, "number:", in.Number)
	fmt.Println("line:", in.Lines[0].ProductName, in.Lines[0].Quantity, "x", in.Lines[0].Rate)
	fmt.Println("tax:", in.Lines[0].TaxRates[3].Percentage+"%", in.Lines[0].TaxRates[3].TaxType)
	// Output:
	// party: 12 number: BILL-42
	// line: Cloud Hosting 2 x 1500
	// tax: 18% levied
}
