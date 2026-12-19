package lib_test

import (
	"context"
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	fa "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExampleGetPlugin() {
	p := fa.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("provide:", p.Provide[0].Name)
	fmt.Println("register:", p.Register[0].Name)

	// Output:
	// name: lariv.finance_accounts
	// version: v0.0.1
	// fingerprint: aead75db-d96a-4b23-aa6b-258a52e758b9
	// dependencies: 11
	// provide: lariv.finance_accounts.provide
	// register: lariv.finance_accounts.register
}

func ExampleSeedExtensions() {
	app := &core.App{}
	_ = (fa.ProvidePhase{}).Begin(app)

	for _, key := range []string{
		"sidebar_items",
		"preferences_addons",
		"source_docs",
		"custom_doc_detail_addons",
		"template_detail_addons",
		"custom_doc_form_addons",
		"template_form_addons",
		"custom_doc_from_template_hooks",
	} {
		_, ok := app.GetItem[*map[string]any]("finance_accounts", key)
		fmt.Printf("%s: %t\n", key, ok)
	}

	// Output:
	// sidebar_items: true
	// preferences_addons: true
	// source_docs: true
	// custom_doc_detail_addons: true
	// template_detail_addons: true
	// custom_doc_form_addons: true
	// template_form_addons: true
	// custom_doc_from_template_hooks: true
}

func ExampleInstall() {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)
	_ = (fa.ProvidePhase{}).Begin(app)

	err := fa.Install(app)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
	acctModel, hasAcct := app.GetItem[*pgdb.Model]("models", "finance_accounts", "account")
	tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "lariv.finance_accounts")
	_, hasCreateSD := app.GetItem[fa.CreateSourceDocFunc]("finance_accounts", "services", "create_source_doc")
	_, hasInsertJE := app.GetItem[fa.InsertJournalEntryFunc]("finance_accounts", "services", "insert_journal_entry")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(*routes))
	fmt.Println("fragments:", len(*frags))
	fmt.Println("account model:", hasAcct, acctModel.Table)
	fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Route)
	fmt.Println("services:", hasCreateSD, hasInsertJE)
	fmt.Println("access admin/superuser:",
		userslib.Allowed(app, fa.AllowAccess, userslib.RoleAdmin),
		userslib.Allowed(app, fa.AllowAccess, userslib.RoleSuperuser))
	fmt.Println("prefs admin/superuser:",
		userslib.Allowed(app, fa.AllowPreferences, userslib.RoleAdmin),
		userslib.Allowed(app, fa.AllowPreferences, userslib.RoleSuperuser))

	// Output:
	// err: <nil>
	// routes: 184
	// fragments: 3
	// account model: true accounts
	// tile: lariv.finance_accounts Accounting building-bank GET /dashboard/finance
	// services: true true
	// access admin/superuser: false true
	// prefs admin/superuser: false true
}

func ExampleSidebarVisible() {
	app := &core.App{}
	_ = userslib.InstallRoleCatalog(app)
	_ = userslib.SetAllowlist(app, fa.AllowAccess, []string{userslib.RoleAdmin})
	app.SetItem(func(ctx context.Context) (int64, string, bool, bool) {
		return 10, userslib.RoleAdmin, false, true
	}, "users", "current_user")

	fmt.Println("ungated:", fa.SidebarVisible(app, context.Background(), fa.SidebarItem{Key: "home"}))
	fmt.Println("access:", fa.SidebarVisible(app, context.Background(), fa.SidebarItem{Key: "acct", Allow: fa.AllowAccess}))
	fmt.Println("prefs:", fa.SidebarVisible(app, context.Background(), fa.SidebarItem{Key: "prefs", Allow: fa.AllowPreferences}))

	// Output:
	// ungated: true
	// access: true
	// prefs: false
}
