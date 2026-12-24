package lib_test

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	attendance "github.com/lariv-in/lariv/plugins/hr_attendance/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func ExampleGetPlugin() {
	p := attendance.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("register:", p.Register[0].Name)
	// Output:
	// name: lariv.hr_attendance
	// version: v0.0.1
	// fingerprint: 78a8bf88-c55b-433d-9be0-a1357b04fe29
	// dependencies: 9
	// register: lariv.hr_attendance.register
}

func ExampleInstall() {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&frags, "html_frags")
	components := map[string]webcomponents.Component{}
	app.SetItem(&components, "web_components")
	apps := map[string]any{}
	app.SetItem(&apps, "dashboard", "apps")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)
	hr.SeedExtensions(app)

	err := attendance.Install(app)
	listPath, _ := httplib.Path(app, "hr_attendance", "list")
	tile, _ := apps["p_hr_attendance"].(dashboard.AppTile)
	item, hasSidebar := app.GetItem[hr.SidebarItem]("hr", "sidebar_items", "attendance")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(routes))
	fmt.Println("fragments:", len(frags))
	fmt.Println("components:", len(components))
	fmt.Println("list path:", listPath)
	fmt.Println("sidebar:", hasSidebar, item.Label, item.Order)
	fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Type == dashboard.PluginTypeAddon)
	fmt.Println("allow view admin/superuser:",
		userslib.Allowed(app, attendance.AllowView, userslib.RoleAdmin),
		userslib.Allowed(app, attendance.AllowView, userslib.RoleSuperuser))
	// Output:
	// err: <nil>
	// routes: 30
	// fragments: 3
	// components: 1
	// list path: /dashboard/hr/attendances
	// sidebar: true Attendance 40
	// tile: p_hr_attendance Attendance true
	// allow view admin/superuser: false true
}
