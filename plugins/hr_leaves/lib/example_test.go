package lib_test

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExampleGetPlugin() {
	p := hrleaves.GetPlugin()
	fmt.Println("name:", p.Name)
	fmt.Println("version:", p.Version)
	fmt.Println("fingerprint:", p.Fingerprint)
	fmt.Println("dependencies:", len(p.Dependencies))
	fmt.Println("register:", p.Register[0].Name)

	// Output:
	// name: lariv.hr_leaves
	// version: v0.0.1
	// fingerprint: 550b5ca1-4378-428d-be64-9d3ea47fa47b
	// dependencies: 8
	// register: lariv.hr_leaves.register
}

func ExampleInstall() {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)

	err := hrleaves.Install(app)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	frags, _ := app.GetItem[*map[string]httplib.HTMLFrag]("html_frags")
	tile, _ := app.GetItem[dashboard.AppTile]("dashboard", "apps", "p_hr_leaves")
	_, hasCredit := app.GetItem[hrleaves.CreditJournalFunc]("hr_leaves", "services", "credit_journal")
	_, hasDelete := app.GetItem[hrleaves.DeleteJournalEntryFunc]("hr_leaves", "services", "delete_journal_entry")
	_, hasBalances := app.GetItem[hrleaves.LeaveBalancesFunc]("hr_leaves", "services", "leave_balances")
	_, hasUnpaid := app.GetItem[hrleaves.UnpaidLeaveDaysFunc]("hr_leaves", "services", "unpaid_leave_days")

	fmt.Println("err:", err)
	fmt.Println("routes:", len(*routes))
	fmt.Println("fragments:", len(*frags))
	fmt.Println("tile:", tile.Key, tile.VerboseName, tile.Icon, tile.Route)
	fmt.Println("services:", hasCredit, hasDelete, hasBalances, hasUnpaid)
	fmt.Println("view admin/superuser:",
		userslib.Allowed(app, hrleaves.AllowView, userslib.RoleAdmin),
		userslib.Allowed(app, hrleaves.AllowView, userslib.RoleSuperuser))
	fmt.Println("mutate admin/superuser:",
		userslib.Allowed(app, hrleaves.AllowMutate, userslib.RoleAdmin),
		userslib.Allowed(app, hrleaves.AllowMutate, userslib.RoleSuperuser))

	// Output:
	// err: <nil>
	// routes: 74
	// fragments: 3
	// tile: p_hr_leaves Leaves calendar GET /dashboard/hr/leaves/applications
	// services: true true true true
	// view admin/superuser: false true
	// mutate admin/superuser: false true
}

func ExampleGetLeaveType() {
	for _, code := range []string{"casual", "sick", "privilege", "co", "lwp", "unknown"} {
		lt, ok := hrleaves.GetLeaveType(code)
		fmt.Printf("%s: ok=%t name=%s mode=%s paid=%t\n", code, ok, hrleaves.LeaveTypeName(code), lt.AccrualMode, lt.IsPaid)
	}

	// Output:
	// casual: ok=true name=Casual mode=periodic paid=true
	// sick: ok=true name=Sick mode=periodic paid=true
	// privilege: ok=true name=Privilege mode=attendance_streak paid=true
	// co: ok=true name=Comp-Off (CO) mode=comp_off paid=true
	// lwp: ok=true name=Leave Without Pay (LWP) mode=none paid=false
	// unknown: ok=false name=unknown mode= paid=false
}

func ExampleComputeWorkingDays() {
	app := &core.App{}
	app.SetItem(hrholidays.ResolveRangeFunc(func(_ context.Context, _ int64, from, to time.Time) ([]hrholidays.ResolvedDay, error) {
		var out []hrholidays.ResolvedDay
		for cur := from; !cur.After(to); cur = cur.AddDate(0, 0, 1) {
			isWorking := cur.Weekday() != time.Sunday && cur.Day() != 8
			out = append(out, hrholidays.ResolvedDay{
				Date:         cur,
				DateKey:      cur.Format("2006-01-02"),
				IsWorkingDay: isWorking,
			})
		}
		return out, nil
	}), "hr_holidays", "services", "resolve_range")

	sd := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	ed := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)

	workDays, _ := hrleaves.ComputeWorkingDays(context.Background(), app, nil, 1, sd, ed, hrleaves.DayPartFull, false)
	sandwichDays, _ := hrleaves.ComputeWorkingDays(context.Background(), app, nil, 1, sd, ed, hrleaves.DayPartFull, true)
	halfDay, _ := hrleaves.ComputeWorkingDays(context.Background(), app, nil, 1, ed, ed, hrleaves.DayPartFirstHalf, false)

	fmt.Println("working:", workDays)
	fmt.Println("sandwich:", sandwichDays)
	fmt.Println("half_day:", halfDay)

	// Output:
	// working: 2
	// sandwich: 4
	// half_day: 0.5
}
