package lib

import (
	"context"
	"net/http"
	"testing"

	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestRoutesRegisterWithoutServeMuxConflict(t *testing.T) {
	mux := http.NewServeMux()
	noop := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	for _, spec := range routes {
		mux.Handle(spec.method+" "+spec.path, noop)
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			mux.Handle(spec.method+" "+httplib.PartialPath(spec.path), noop)
		}
		if spec.method == http.MethodGet {
			mux.Handle(http.MethodGet+" "+httplib.NavPath(spec.path), noop)
		}
	}
}

func TestEmployeeDetailLinksRegistered(t *testing.T) {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)
	hr.SeedExtensions(app)

	if err := Install(app); err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	for _, link := range hr.EmployeeDetailLinks(app) {
		u, err := link.URL(app, context.Background(), 42)
		if err != nil {
			t.Fatalf("link %q URL error: %v", link.Key, err)
		}
		got[link.Key] = u
	}

	want := map[string]string{
		"overview":          "/dashboard/hr/employees/42/overview",
		"overtime_pending":  "/dashboard/hr/employees/42/overtime/pending",
		"overtime_approved": "/dashboard/hr/employees/42/overtime/approved",
		"overtime_rejected": "/dashboard/hr/employees/42/overtime/rejected",
		"overtime_payouts":  "/dashboard/hr/employees/42/overtime/payouts",
	}
	for k, w := range want {
		if got[k] != w {
			t.Fatalf("link %q = %q, want %q", k, got[k], w)
		}
	}
}

func TestSafeOvertimeRedirect(t *testing.T) {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)
	if err := Install(app); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		in, want string
	}{
		{"/dashboard/hr/employees/42/overtime/pending", "/dashboard/hr/employees/42/overtime/pending"},
		{"/dashboard/hr/overtime-queue/approved", "/dashboard/hr/overtime-queue/approved"},
		{"//evil.example/path", "/dashboard/hr/overtime-queue/pending"},
		{"https://evil.example/path", "/dashboard/hr/overtime-queue/pending"},
		{"", "/dashboard/hr/overtime-queue/pending"},
	}
	for _, tc := range cases {
		if got := safeOvertimeRedirect(app, tc.in); got != tc.want {
			t.Fatalf("safeOvertimeRedirect(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseOvertimeIDs(t *testing.T) {
	got := parseOvertimeIDs([]string{" 10 ", "bad", "0", "-3", "10", "22", ""})
	want := []int64{10, 22}
	if len(got) != len(want) {
		t.Fatalf("parseOvertimeIDs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("parseOvertimeIDs[%d] = %d, want %d", i, got[i], want[i])
		}
	}
}
