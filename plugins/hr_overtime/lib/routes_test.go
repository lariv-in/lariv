package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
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
		if strings.Contains(spec.path, "/overtime-queue") {
			t.Fatalf("unexpected legacy route path %q", spec.path)
		}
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
		"overtime": "/dashboard/hr/employees/42/overtime",
	}
	if len(got) != len(want) {
		t.Fatalf("got links %v, want %v", got, want)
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
		{"/dashboard/hr/employees/42/overtime", "/dashboard/hr/employees/42/overtime"},
		{"/dashboard/hr/overtime", "/dashboard/hr/overtime"},
		{"/dashboard/hr/overtime?scanned=3", "/dashboard/hr/overtime?scanned=3"},
		{"/dashboard/hr/overtime/queue/12", "/dashboard/hr/overtime/queue/12"},
		{"/dashboard/hr/overtime-queue/approved", "/dashboard/hr/overtime"},
		{"//evil.example/path", "/dashboard/hr/overtime"},
		{"https://evil.example/path", "/dashboard/hr/overtime"},
		{"", "/dashboard/hr/overtime"},
	}
	for _, tc := range cases {
		if got := safeOvertimeRedirect(app, tc.in); got != tc.want {
			t.Fatalf("safeOvertimeRedirect(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestOvertimePayoutsPartialRespectsDefaultVisibility(t *testing.T) {
	app := &core.App{}
	routeMap := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routeMap, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	if err := userslib.GrantAllowlist(app, AllowView, "employee"); err != nil {
		t.Fatal(err)
	}
	if err := userslib.GrantAllowlist(app, AllowView, "hr_manager"); err != nil {
		t.Fatal(err)
	}
	if err := userslib.GrantAllowlist(app, AllowMutate, "hr_manager"); err != nil {
		t.Fatal(err)
	}

	getter := routeMap["QUERY /dashboard/hr/overtime"]
	if getter == nil {
		t.Fatal("missing route QUERY /dashboard/hr/overtime")
	}
	route, err := getter(app)
	if err != nil {
		t.Fatal(err)
	}

	// View-only employee gets 403 for table=payouts.
	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 42, "employee", false, true
	}, "users", "current_user")
	req := httptest.NewRequest(httplib.MethodQuery, "/dashboard/hr/overtime?table=payouts", nil)
	rec := httptest.NewRecorder()
	route.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("view-only table=payouts = %d, want 403 (body=%q)", rec.Code, rec.Body.String())
	}

	// Role with hr_overtime.mutate passes the visibility guard (fails later only because no PG pool is wired).
	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 7, "hr_manager", false, true
	}, "users", "current_user")
	req = httptest.NewRequest(httplib.MethodQuery, "/dashboard/hr/overtime?table=payouts", nil)
	rec = httptest.NewRecorder()
	route.Handler.ServeHTTP(rec, req)
	if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
		t.Fatalf("mutate role table=payouts = %d, should pass visibility guard", rec.Code)
	}

	// Superuser passes the visibility guard.
	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 1, userslib.RoleSuperuser, true, true
	}, "users", "current_user")
	req = httptest.NewRequest(httplib.MethodQuery, "/dashboard/hr/overtime?table=payouts", nil)
	rec = httptest.NewRecorder()
	route.Handler.ServeHTTP(rec, req)
	if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
		t.Fatalf("superuser table=payouts = %d, should pass visibility guard", rec.Code)
	}
}

func TestVisibilityHooksEnableAndDisableSections(t *testing.T) {
	app := &core.App{}
	routeMap := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routeMap, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = userslib.InstallRoleCatalog(app)
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	if err := userslib.GrantAllowlist(app, AllowView, "employee"); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	empActor := userslib.Actor{UserID: 42, Role: "employee", Superuser: false}
	superActor := userslib.Actor{UserID: 1, Role: userslib.RoleSuperuser, Superuser: true}

	// Defaults before hooks.
	if !isCardVisible(app, ctx, empActor, ScopeGlobal, nil, CardApprovedOT) {
		t.Fatal("approved_ot card should default to visible")
	}
	if isTableVisible(app, ctx, empActor, ScopeGlobal, nil, TablePayouts) {
		t.Fatal("payouts table should default to hidden for view-only employee")
	}
	if !isTableVisible(app, ctx, superActor, ScopeGlobal, nil, TablePayouts) {
		t.Fatal("payouts table should default to visible for superuser")
	}

	// Card hook hides only CardUndertime for user 42.
	RegisterCardVisibilityHook(app, VisibilityHook{
		Key:   "hide_undertime_for_42",
		Order: 10,
		Visible: func(_ *core.App, _ context.Context, sc SectionContext) (bool, bool) {
			if sc.Actor.UserID == 42 && sc.Key == CardUndertime {
				return false, true
			}
			return false, false
		},
	})
	if isCardVisible(app, ctx, empActor, ScopeGlobal, nil, CardUndertime) {
		t.Fatal("undertime card should be hidden for user 42")
	}
	if !isCardVisible(app, ctx, empActor, ScopeGlobal, nil, CardApprovedOT) {
		t.Fatal("approved_ot card should remain visible for user 42")
	}
	if !isCardVisible(app, ctx, superActor, ScopeGlobal, nil, CardUndertime) {
		t.Fatal("undertime card should remain visible for superuser")
	}

	// Table hooks compose by (Order, Key): lower order hides rejected and enables payouts; higher order hides payouts again for user 99.
	RegisterTableVisibilityHook(app, VisibilityHook{
		Key:   "custom_tables",
		Order: 10,
		Visible: func(_ *core.App, _ context.Context, sc SectionContext) (bool, bool) {
			if sc.Key == TableRejected && sc.Actor.UserID == 42 {
				return false, true
			}
			if sc.Key == TablePayouts && sc.Actor.Role == "employee" {
				return true, true
			}
			return false, false
		},
	})
	RegisterTableVisibilityHook(app, VisibilityHook{
		Key:   "deny_payouts_99",
		Order: 20,
		Visible: func(_ *core.App, _ context.Context, sc SectionContext) (bool, bool) {
			if sc.Key == TablePayouts && sc.Actor.UserID == 99 {
				return false, true
			}
			return false, false
		},
	})

	if isTableVisible(app, ctx, empActor, ScopeGlobal, nil, TableRejected) {
		t.Fatal("rejected table should be hidden for user 42")
	}
	if !isTableVisible(app, ctx, empActor, ScopeGlobal, nil, TablePayouts) {
		t.Fatal("payouts table should be enabled by hook for user 42")
	}
	emp99 := userslib.Actor{UserID: 99, Role: "employee", Superuser: false}
	if isTableVisible(app, ctx, emp99, ScopeGlobal, nil, TablePayouts) {
		t.Fatal("payouts table should be overridden back to hidden by higher-order hook for user 99")
	}

	// Partial QUERY endpoint enforces the hook decision (table=rejected -> 403 for user 42).
	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 42, "employee", false, true
	}, "users", "current_user")
	route, err := routeMap["QUERY /dashboard/hr/overtime"](app)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(httplib.MethodQuery, "/dashboard/hr/overtime?table=rejected", nil)
	rec := httptest.NewRecorder()
	route.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("hook-disabled table=rejected = %d, want 403", rec.Code)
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
