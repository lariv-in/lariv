package lib_test

import (
	"fmt"
	"net/http"
	"time"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	holidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExampleGetPlugin() {
	p := holidays.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("register:", p.Register[0].Name)
	// Output:
	// name: lariv.hr_holidays
	// version: v0.0.1
	// fingerprint: d1700691-b58f-4c52-b1ac-0246219b02d1
	// dependencies: 8
	// register: lariv.hr_holidays.register
}

func ExampleResolveDayFromData() {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	ws := time.Date(0, 1, 1, 9, 30, 0, 0, time.UTC)
	we := time.Date(0, 1, 1, 18, 30, 0, 0, time.UTC)
	exp := 8 * time.Hour

	sched := holidays.WorkSchedule{
		Name:                "Standard",
		Timezone:            "Asia/Kolkata",
		WeeklyOffDays:       []int16{int16(time.Sunday)},
		WorkStart:           &ws,
		WorkEnd:             &we,
		ExpectedHours:       &exp,
		WeekendOTMultiplier: 1.5,
		HolidayOTMultiplier: 2.0,
	}

	mon := time.Date(2026, 12, 7, 10, 0, 0, 0, loc)
	sun := time.Date(2026, 12, 6, 10, 0, 0, 0, loc)

	rMon := holidays.ResolveDayFromData(mon, sched, nil, []holidays.OffBlock{
		{
			Kind:  holidays.OffBlockPaidOff,
			Start: time.Date(2026, 12, 7, 16, 30, 0, 0, loc),
			End:   time.Date(2026, 12, 7, 18, 30, 0, 0, loc),
		},
	})
	rSun := holidays.ResolveDayFromData(sun, sched, nil, nil)
	rOverride := holidays.ResolveDayFromData(sun, sched, []holidays.HolidayEvent{
		{Date: "2026-12-06", Kind: holidays.HolidayWorkingOverride},
	}, nil)

	fmt.Println("mon:", rMon.DayType, rMon.IsWorkingDay, rMon.ExpectedHours, rMon.ExcusedIntervals[0].Duration())
	fmt.Println("sun:", rSun.DayType, rSun.IsWorkingDay, rSun.OTMultiplier)
	fmt.Println("sun override:", rOverride.DayType, rOverride.IsWorkingDay, rOverride.OTMultiplier)
	// Output:
	// mon: working true 8h0m0s 2h0m0s
	// sun: weekend false 1.5
	// sun override: working true 1
}

func ExampleInstall() {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	apps := map[string]any{}
	app.SetItem(&apps, "dashboard", "apps")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)
	hr.SeedExtensions(app)

	err := holidays.Install(app)
	_, hasDay := app.GetItem[holidays.ResolveDayFunc]("hr_holidays", "services", "resolve_day")
	_, hasRange := app.GetItem[holidays.ResolveRangeFunc]("hr_holidays", "services", "resolve_range")
	_, hasSched := app.GetItem[holidays.EffectiveScheduleFunc]("hr_holidays", "services", "effective_schedule")
	tile, _ := apps["p_hr_holidays"].(dashboard.AppTile)

	fmt.Println("err:", err)
	fmt.Println("routes:", len(routes))
	fmt.Println("fragments:", len(frags))
	fmt.Println("services:", hasDay, hasRange, hasSched)
	fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Type == dashboard.PluginTypeAddon)
	fmt.Println("allow view admin/superuser:",
		userslib.Allowed(app, holidays.AllowView, userslib.RoleAdmin),
		userslib.Allowed(app, holidays.AllowView, userslib.RoleSuperuser))
	// Output:
	// err: <nil>
	// routes: 64
	// fragments: 3
	// services: true true true
	// tile: p_hr_holidays Calendar & Off Days true
	// allow view admin/superuser: false true
}
