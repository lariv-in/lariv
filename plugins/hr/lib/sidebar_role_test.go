package lib_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	hrattendance "github.com/lariv-in/lariv/plugins/hr_attendance/lib"
	hrholidays "github.com/lariv-in/lariv/plugins/hr_holidays/lib"
	holidayfragments "github.com/lariv-in/lariv/plugins/hr_holidays/lib/fragments"
	hrleaves "github.com/lariv-in/lariv/plugins/hr_leaves/lib"
	hrovertime "github.com/lariv-in/lariv/plugins/hr_overtime/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestAccountantSidebar(t *testing.T) {
	app := hrRoleSidebarApp(t, func(context.Context) (int64, string, bool, bool) {
		return 4, "accountant", false, true
	})
	for _, name := range []string{hrholidays.AllowView, hrattendance.AllowView, hrleaves.AllowView, hrovertime.AllowView} {
		if err := usersLib.GrantAllowlist(app, name, "accountant"); err != nil {
			t.Fatal(err)
		}
	}
	html := renderRoleSidebar(t, hr.Menu(app, "holidays"))
	if strings.Count(html, "<lariv-sidebar-menu ") != 1 || !strings.Contains(html, `title="HR"`) {
		t.Fatalf("accountant sidebar = %s", html)
	}
	for _, want := range []string{
		`href="/dashboard/hr/holidays" active`,
		`href="/dashboard/hr/attendances"`,
		`href="/dashboard/hr/leaves"`,
		`href="/dashboard/hr/overtime/applications"`,
		`<lariv-sidebar-menu-dropdown title="Calendar" open>`,
		`<lariv-sidebar-menu-dropdown title="Overtime">`,
		"Holidays",
		"Attendance",
		"Leaves",
		"Overtime",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("sidebar missing %q\n%s", want, html)
		}
	}
	for _, absent := range []string{">People<", ">Preferences<", "Approve leaves", "Approve overtime", `<lariv-sidebar-menu-dropdown title="Leaves">`} {
		if strings.Contains(html, absent) {
			t.Fatalf("sidebar includes %q\n%s", absent, html)
		}
	}

	nav := holidayfragments.Page{Title: "Holidays", Menu: "holidays", Main: templ.Raw("<p>list</p>")}
	var buf bytes.Buffer
	if err := holidayfragments.Nav(app, nav).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `slot="sidebar"`) || !strings.Contains(buf.String(), `title="HR"`) {
		t.Fatalf("holiday page sidebar = %s", buf.String())
	}
}

func TestSuperuserSidebarKeepsAdminLinks(t *testing.T) {
	app := hrRoleSidebarApp(t, func(context.Context) (int64, string, bool, bool) {
		return 1, usersLib.RoleSuperuser, true, true
	})
	html := renderRoleSidebar(t, hr.Menu(app, "leaves"))
	for _, want := range []string{
		">People<",
		">Preferences<",
		`href="/dashboard/hr/leaves" active`,
		`href="/dashboard/hr/overtime/applications"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("sidebar missing %q\n%s", want, html)
		}
	}
	if strings.Contains(html, "Approve leaves") {
		t.Fatalf("superuser sidebar = %s", html)
	}
}

func TestManagerSeesApprovalLinks(t *testing.T) {
	app := hrRoleSidebarApp(t, func(context.Context) (int64, string, bool, bool) {
		return 8, "accountant", false, true
	})
	if err := usersLib.GrantAllowlist(app, hrleaves.AllowView, "accountant"); err != nil {
		t.Fatal(err)
	}
	if err := usersLib.GrantAllowlist(app, hrovertime.AllowView, "accountant"); err != nil {
		t.Fatal(err)
	}
	app.SetItem(hr.UserIsLeaveManagerFunc(func(context.Context, int64) (bool, error) {
		return true, nil
	}), hr.Namespace, "services", "user_is_leave_manager")
	html := renderRoleSidebar(t, hr.Menu(app, "leaves"))
	for _, want := range []string{
		`href="/dashboard/hr/leaves" active`,
		`<lariv-sidebar-menu-dropdown title="Overtime">`,
		`href="/dashboard/hr/overtime/applications"`,
		`href="/dashboard/hr/overtime/approved"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("sidebar missing %q\n%s", want, html)
		}
	}
}

func TestEmployeeMenuHidesLeaveJournalForNonSuperuser(t *testing.T) {
	employeeApp := hrRoleSidebarApp(t, func(context.Context) (int64, string, bool, bool) {
		return 4, "accountant", false, true
	})
	for _, name := range []string{hr.AllowHrPeopleView, hrleaves.AllowView, hrleaves.AllowMutate} {
		if err := usersLib.GrantAllowlist(employeeApp, name, "accountant"); err != nil {
			t.Fatal(err)
		}
	}
	empHTML := renderRoleSidebar(t, hr.EmployeeMenu(employeeApp, context.Background(), 9, "Alice", "detail"))
	if strings.Contains(empHTML, "Leave Journal") || strings.Contains(empHTML, "/employees/9/journal") {
		t.Fatalf("non-superuser employee menu includes Leave Journal:\n%s", empHTML)
	}
	if !strings.Contains(empHTML, "Leave Allocation") {
		t.Fatalf("non-superuser employee menu missing Leave Allocation:\n%s", empHTML)
	}

	superApp := hrRoleSidebarApp(t, func(context.Context) (int64, string, bool, bool) {
		return 1, usersLib.RoleSuperuser, true, true
	})
	superHTML := renderRoleSidebar(t, hr.EmployeeMenu(superApp, context.Background(), 9, "Alice", "leave_journal"))
	if !strings.Contains(superHTML, "Leave Journal") || !strings.Contains(superHTML, "/employees/9/journal") {
		t.Fatalf("superuser employee menu missing Leave Journal:\n%s", superHTML)
	}
}

func hrRoleSidebarApp(t *testing.T, user func(context.Context) (int64, string, bool, bool)) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	app.SetItem(user, "users", "current_user")
	hr.SeedExtensions(app)
	if err := hr.Install(app); err != nil {
		t.Fatal(err)
	}
	for _, install := range []func(*core.App) error{hrholidays.Install, hrattendance.Install, hrleaves.Install, hrovertime.Install} {
		if err := install(app); err != nil {
			t.Fatal(err)
		}
	}
	return app
}

func renderRoleSidebar(t *testing.T, component templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := component.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}
