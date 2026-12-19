package lib_test

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	websitelib "github.com/lariv-in/lariv/plugins/website/lib"
	websiteenv "github.com/lariv-in/lariv/plugins/website_script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = scriptenv.Install(app)

	app.SetItem(websitelib.CreateRouteFunc(func(_ context.Context, in websitelib.CreateRouteInput) (int64, error) {
		fmt.Println("created:", in.Path, "page:", in.PageID)
		return 42, nil
	}), "website", "services", "create_route")
	app.SetItem(websitelib.GetRouteFunc(func(_ context.Context, id int64) (websitelib.RouteInfo, error) {
		return websitelib.RouteInfo{ID: id, Path: "/about", PageID: 7, IsActive: true, Theme: "default"}, nil
	}), "website", "services", "get_route")
	app.SetItem(websitelib.DeleteRouteFunc(func(_ context.Context, id int64) error {
		fmt.Println("deleted route:", id)
		return nil
	}), "website", "services", "delete_route")

	_ = websiteenv.Install(app)

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local id = lariv.create_website_route({ path = "/about", page_id = 7 })
		 local r = lariv.get_website_route({ id = id })
		 return r.path .. ":" .. tostring(r.is_active)`,
		scriptenv.DefaultLimits,
	)
	fmt.Println("route:", res, "err:", err)

	for _, b := range scriptenv.ListHITLBindings(app) {
		if b.Name == "delete_website_route" {
			out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(42)}})
			fmt.Println("hitl:", out, "err:", err)
		}
	}
	// Output:
	// created: /about page: 7
	// route: /about:true err: <nil>
	// deleted route: 42
	// hitl: map[deleted:true id:42] err: <nil>
}
