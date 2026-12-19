package lib_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/lariv-in/lariv/core"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	invlog "github.com/lariv-in/lariv/plugins/finance_invoices_log/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func ExampleGetPlugin() {
	p := invlog.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("register:", p.Register[0].Name)

	// Output:
	// name: lariv.finance_invoices_log
	// version: v0.0.1
	// fingerprint: 7daea665-0338-4ef4-97bd-8e06bd5807c3
	// dependencies: 8
	// register: lariv.finance_invoices_log.register
}

func ExampleInstall() {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&map[string]any{}, "finance_invoices", "detail_menu_items")
	app.SetItem(&map[string]any{}, "finance_invoices", "transition_hooks")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	app.SetItem(func(context.Context) (int64, string, bool, bool) { return 0, "", false, false }, "users", "current_user")

	err := invlog.Install(app)
	item, hasItem := app.GetItem[financeinvoices.DetailMenuItem]("finance_invoices", "detail_menu_items", "logs")
	hook, hasHook := app.GetItem[financeinvoices.TransitionHook]("finance_invoices", "transition_hooks", "finance_invoices_log")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(routes))
	fmt.Println("fragments:", len(frags))
	fmt.Println("menu item:", hasItem, item.Title, item.Order, item.Href(app, financeinvoices.KindPosted, 42))
	fmt.Println("transition hook:", hasHook, hook.ID)

	// Output:
	// err: <nil>
	// routes: 20
	// fragments: 3
	// menu item: true Logs 20 /dashboard/finance-invoices/posted/42/logs
	// transition hook: true finance_invoices_log
}

func ExampleInstall_superuserGuard() {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&map[string]any{}, "finance_invoices", "detail_menu_items")
	app.SetItem(&map[string]any{}, "finance_invoices", "transition_hooks")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	app.SetItem(func(context.Context) (int64, string, bool, bool) { return 7, "admin", false, true }, "users", "current_user")

	_ = invlog.Install(app)
	key, _ := httplib.Key(app, "finance_invoices_log", "posted_logs")
	rt, _ := routes[key](app)
	req := httptest.NewRequest(http.MethodGet, "/dashboard/finance-invoices/posted/1/logs", nil)
	rec := httptest.NewRecorder()
	rt.Handler.ServeHTTP(rec, req)

	fmt.Println("status:", rec.Code)

	// Output:
	// status: 403
}
