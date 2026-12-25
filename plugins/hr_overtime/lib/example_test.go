package lib_test

import (
	"fmt"
	"net/http"
	"time"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	hrovertime "github.com/lariv-in/lariv/plugins/hr_overtime/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExampleGetPlugin() {
	p := hrovertime.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("register:", p.Register[0].Name)

	// Output:
	// name: lariv.hr_overtime
	// version: v0.0.1
	// fingerprint: 568fc6b5-71b1-4d3c-9967-7bc8c47aa5b0
	// dependencies: 8
	// register: lariv.hr_overtime.register
}

func ExampleInstall() {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)

	err := hrovertime.Install(app)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
	tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "p_hr_overtime")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(*routes))
	fmt.Println("fragments:", len(*frags))
	fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Route)
	fmt.Println("view admin/superuser:",
		userslib.Allowed(app, hrovertime.AllowView, userslib.RoleAdmin),
		userslib.Allowed(app, hrovertime.AllowView, userslib.RoleSuperuser))
	fmt.Println("mutate admin/superuser:",
		userslib.Allowed(app, hrovertime.AllowMutate, userslib.RoleAdmin),
		userslib.Allowed(app, hrovertime.AllowMutate, userslib.RoleSuperuser))

	// Output:
	// err: <nil>
	// routes: 42
	// fragments: 3
	// tile: p_hr_overtime Overtime briefcase GET /dashboard/hr/overtime-queue/pending
	// view admin/superuser: false true
	// mutate admin/superuser: false true
}

func ExampleDebounceIntervals() {
	base := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	ivs := []hrovertime.TimeInterval{
		{Start: base.Add(13 * time.Hour), End: base.Add(17 * time.Hour)},
		{Start: base.Add(9 * time.Hour), End: base.Add(12 * time.Hour)},
		{Start: base.Add(12*time.Hour + 10*time.Minute), End: base.Add(12*time.Hour + 50*time.Minute)},
		{Start: base.Add(18 * time.Hour), End: base.Add(20 * time.Hour)},
	}
	merged := hrovertime.DebounceIntervals(ivs, 15*time.Minute)
	fmt.Println("count:", len(merged))
	fmt.Println("total:", hrovertime.TotalDuration(merged))

	// Output:
	// count: 2
	// total: 10h0m0s
}

func ExampleComputeDayOvertime() {
	day := hrholidays.ResolvedDay{
		DateKey:      "2026-12-08",
		DayType:      hrholidays.DayHoliday,
		IsWorkingDay: false,
		OTMultiplier: 2.0,
	}
	start := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	att := []hrovertime.TimeInterval{
		{Start: start, End: start.Add(9*time.Hour + 30*time.Minute)},
	}
	res := hrovertime.ComputeDayOvertime(day, att, 2*time.Hour, 8*time.Hour)
	fmt.Println("ot:", res.OvertimeDuration)
	fmt.Println("weighted:", res.WeightedOvertime)
	fmt.Println("proposed_co:", res.ProposedCO)

	// Output:
	// ot: 8h0m0s
	// weighted: 16h0m0s
	// proposed_co: 1
}

func ExampleComputeHourlyRateFromBase() {
	salary := "21000"
	base, rate := hrovertime.ComputeHourlyRateFromBase(&salary, nil, 8*time.Hour)
	fmt.Printf("base: %.0f\n", base)
	fmt.Printf("rate: %s/hr\n", hrovertime.FormatINR(rate))
	fmt.Printf("16h payout: %s\n", hrovertime.FormatINR(16*rate))

	// Output:
	// base: 21000
	// rate: ₹100.96/hr
	// 16h payout: ₹1,615.38
}
