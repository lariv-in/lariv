package lib_test

import (
	"fmt"
	"net/http"
	"time"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExampleGetPlugin() {
	p := hr.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("provide:", p.Provide[0].Name)
	fmt.Println("register:", p.Register[0].Name)
	// Output:
	// name: lariv.hr
	// version: v0.0.1
	// fingerprint: d8021f80-2c78-4979-b5a1-716ab84d74f1
	// dependencies: 12
	// provide: lariv.hr.provide
	// register: lariv.hr.register
}

func ExampleProvidePhase_Begin() {
	app := &core.App{}
	_ = (hr.ProvidePhase{}).Begin(app)

	for _, key := range []string{
		hr.SidebarItemsKey,
		hr.EmployeeDetailLinksKey,
		hr.EmployeeDetailActionsKey,
		hr.EmployeeBulkActionsKey,
		hr.PreferencesAddonsKey,
	} {
		_, ok := app.GetItem[*map[string]any](hr.Namespace, key)
		fmt.Printf("%s: %t\n", key, ok)
	}
	// Output:
	// sidebar_items: true
	// employee_detail_links: true
	// employee_detail_actions: true
	// employee_bulk_actions: true
	// preferences_addons: true
}

func ExampleInstall() {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)
	_ = (hr.ProvidePhase{}).Begin(app)

	err := hr.Install(app)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
	empModel, hasEmp := app.GetItem[*pgdb.Model]("models", hr.Namespace, "employee")
	tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", hr.AppTileKey)
	_, hasGetEmp := app.GetItem[hr.GetEmployeeFunc](hr.Namespace, "services", "get_employee")
	_, hasPunchIn := app.GetItem[hr.PunchInFunc](hr.Namespace, "services", "punch_in")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(*routes))
	fmt.Println("fragments:", len(*frags))
	fmt.Println("employee model:", hasEmp, empModel.Table)
	fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Route)
	fmt.Println("services:", hasGetEmp, hasPunchIn)
	fmt.Println("allow home admin/superuser:",
		hr.Allowed(app, hr.AllowHrHome, userslib.RoleAdmin),
		hr.Allowed(app, hr.AllowHrHome, userslib.RoleSuperuser))
	// Output:
	// err: <nil>
	// routes: 44
	// fragments: 3
	// employee model: true hr_employees
	// tile: p_hr HR users-group GET /dashboard/hr
	// services: true true
	// allow home admin/superuser: false true
}

func ExampleRenderEmployeeCode() {
	joined := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)
	emp := hr.Employee{ID: 7, UserID: 42, DateOfJoining: &joined}
	user := hr.UserSnapshot{ID: 42, Name: "Asha Rao", Role: hr.RoleUnassigned}

	defCode, _ := hr.RenderEmployeeCode("", emp, user)
	customCode, _ := hr.RenderEmployeeCode("EMP-{{ .employee.joined }}-{{ printf \"%04d\" .user.id }}", emp, user)

	fmt.Println("default:", defCode)
	fmt.Println("custom:", customCode)
	// Output:
	// default: 202600042
	// custom: EMP-2026-0042
}

func ExampleCollectStreaks() {
	mon, _ := hr.NewCivilDate(2026, time.June, 1) // Monday
	tue, _ := hr.NewCivilDate(2026, time.June, 2)
	wed, _ := hr.NewCivilDate(2026, time.June, 3)
	thu, _ := hr.NewCivilDate(2026, time.June, 4)
	fri, _ := hr.NewCivilDate(2026, time.June, 5)
	nextMon, _ := hr.NewCivilDate(2026, time.June, 8)
	tueNext, _ := hr.NewCivilDate(2026, time.June, 9)

	closed := map[hr.CivilDate]struct{}{
		mon: {}, tue: {}, thu: {}, fri: {}, nextMon: {},
	}
	holidays := map[hr.CivilDate]struct{}{wed: {}} // skipped without breaking streak

	streaks := hr.CollectStreaks(mon, tueNext, closed, holidays, nil, 4)
	chunks := hr.PrivilegeGrantChunks(streaks[0], 2)

	fmt.Println("streaks:", len(streaks), "len:", len(streaks[0]))
	fmt.Println("chunks:", len(chunks), "first:", chunks[0][0], chunks[0][1])
	// Output:
	// streaks: 1 len: 5
	// chunks: 2 first: 2026-06-01 2026-06-02
}
