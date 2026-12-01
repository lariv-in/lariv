package lib

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestEmployeeCrumbs(t *testing.T) {
	app := hrSidebarApp(t)
	emp := employeeCrumbs(app, 7, "Ada")
	if len(emp) != 2 || emp[0].Label != "People" || emp[0].Href != "/dashboard/hr/people?tab=employees" || emp[1].Label != "Ada" || emp[1].Href != "" {
		t.Fatalf("employee crumbs = %+v", emp)
	}
	ex := exEmployeeCrumbs(app, 8, "")
	if len(ex) != 2 || ex[0].Href != "/dashboard/hr/people?tab=ex_employees" || ex[1].Label != "#8" {
		t.Fatalf("ex-employee crumbs = %+v", ex)
	}
}

func TestEmployeeDetailSidebar(t *testing.T) {
	app := hrSidebarApp(t)
	html := renderSidebar(t, employeeRecordSidebar(app, context.Background(), 7, "Ada", "detail"))
	for _, want := range []string{
		`<lariv-sidebar-menu title="Employee: Ada">`,
		`href="/dashboard/hr/employees/7" active`,
		`Detail`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("sidebar missing %q\n%s", want, html)
		}
	}
}

func TestExEmployeeDetailSidebar(t *testing.T) {
	app := hrSidebarApp(t)
	html := renderSidebar(t, exEmployeeRecordSidebar(app, 8, "Bea"))
	for _, want := range []string{
		`<lariv-sidebar-menu title="Ex-employee: Bea">`,
		`href="/dashboard/hr/ex-employees/8" active`,
		`Detail`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("sidebar missing %q\n%s", want, html)
		}
	}
}

func hrSidebarApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	SeedExtensions(app)
	if err := installRoutes(app); err != nil {
		t.Fatalf("installRoutes: %v", err)
	}
	installBaseExtensions(app)
	return app
}

func renderSidebar(t *testing.T, component templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := component.Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}
