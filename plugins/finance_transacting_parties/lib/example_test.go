package lib_test

import (
	"context"
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	ftplib "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	party "github.com/lariv-in/lariv/plugins/transacting_party/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExampleGetPlugin() {
	p := ftplib.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("provide:", p.Provide[0].Name)
	fmt.Println("register:", p.Register[0].Name)
	// Output:
	// name: lariv.finance_transacting_parties
	// version: v0.0.1
	// fingerprint: b7a3ca88-cca3-4d66-8d8d-40dc156e8d82
	// dependencies: 12
	// provide: lariv.finance_transacting_parties.provide
	// register: lariv.finance_transacting_parties.register
}

func ExampleInstall() {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)

	ftplib.SeedExtensions(app)
	err := ftplib.Install(app)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
	sidebar, _ := app.GetItem[financeaccounts.SidebarItem]("finance_accounts", "sidebar_items", "transacting_parties")
	_, hasChrome := app.GetItem[ftplib.PartyChromeFunc]("finance_transacting_parties", "services", "party_chrome")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(*routes))
	fmt.Println("fragments:", len(*frags))
	fmt.Println("party_chrome:", hasChrome)
	fmt.Println("sidebar:", sidebar.Key, sidebar.Label, sidebar.Order, sidebar.External)
	fmt.Println("allow admin/superuser:",
		userslib.Allowed(app, ftplib.AllowAccess, userslib.RoleAdmin),
		userslib.Allowed(app, ftplib.AllowAccess, userslib.RoleSuperuser))
	// Output:
	// err: <nil>
	// routes: 14
	// fragments: 3
	// party_chrome: true
	// sidebar: transacting_parties Transacting parties 40 true
	// allow admin/superuser: false true
}

func ExamplePartyChromeFunc() {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&map[string]any{}, "finance_accounts", "sidebar_items")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	app.SetItem(party.GetTransactingPartyFunc(func(_ context.Context, id int64) (party.TransactingPartyRecord, error) {
		return party.TransactingPartyRecord{ID: id, Name: "Acme Corp", Kind: "Company"}, nil
	}), "transacting_party", "services", "get_transacting_party")

	ftplib.SeedExtensions(app)
	_ = ftplib.Install(app)
	app.SetItem(ftplib.TransactingPartySidebarLink{
		Key:   "invoices",
		Title: "Invoices",
		Order: 50,
		Href:  func(_ *core.App, id int64) string { return fmt.Sprintf("/dashboard/finance/transacting-parties/%d/journal/invoices", id) },
	}, "finance_transacting_parties", "sidebar_items", "invoices")

	chromeFn, _ := app.GetItem[ftplib.PartyChromeFunc]("finance_transacting_parties", "services", "party_chrome")
	chrome, err := chromeFn(context.Background(), 7, "invoices", "Invoices")
	fmt.Println("err:", err)
	fmt.Println("name:", chrome.Name)
	fmt.Println("last crumb:", chrome.Crumbs[len(chrome.Crumbs)-1].Label)
	fmt.Println("section:", chrome.Sections[0].Title)
	for _, it := range chrome.Sections[0].Items {
		fmt.Printf("- %s active=%v href=%s\n", it.Title, it.Active, it.Href)
	}
	// Output:
	// err: <nil>
	// name: Acme Corp
	// last crumb: Invoices
	// section: Transacting party: Acme Corp
	// - Detail active=false href=/dashboard/finance/transacting-parties/7
	// - Journal active=false href=/dashboard/finance/transacting-parties/7/journal
	// - Invoices active=true href=/dashboard/finance/transacting-parties/7/journal/invoices
}
