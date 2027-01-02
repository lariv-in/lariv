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
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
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

func TestLeaveJournalRoutesSuperuserOnly(t *testing.T) {
	app := &core.App{}
	routeMap := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routeMap, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	_ = usersLib.InstallRoleCatalog(app)
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{hr.AllowHrPeopleView, AllowView, AllowMutate} {
		if err := usersLib.GrantAllowlist(app, name, "employee"); err != nil {
			t.Fatal(err)
		}
	}

	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 42, "employee", false, true
	}, "users", "current_user")

	journalRoutes := []struct {
		key    string
		target string
		id     string
	}{
		{"GET /dashboard/hr/leaves/employees/{id}/journal", "/dashboard/hr/leaves/employees/1/journal", "1"},
		{"QUERY /dashboard/hr/leaves/employees/{id}/journal", "/dashboard/hr/leaves/employees/1/journal", "1"},
		{"POST /dashboard/hr/leaves/employees/{id}/journal/recalculate", "/dashboard/hr/leaves/employees/1/journal/recalculate", "1"},
		{"POST /dashboard/hr/leaves/journal/recalculate", "/dashboard/hr/leaves/journal/recalculate", ""},
		{"GET /dashboard/hr/leaves/journal/{id}/edit", "/dashboard/hr/leaves/journal/1/edit", "1"},
		{"POST /dashboard/hr/leaves/journal/{id}/edit", "/dashboard/hr/leaves/journal/1/edit", "1"},
		{"GET /dashboard/hr/leaves/journal/{id}/delete", "/dashboard/hr/leaves/journal/1/delete", "1"},
		{"POST /dashboard/hr/leaves/journal/{id}/delete", "/dashboard/hr/leaves/journal/1/delete", "1"},
	}
	for _, tc := range journalRoutes {
		getter, ok := routeMap[tc.key]
		if !ok {
			t.Fatalf("missing route %q", tc.key)
		}
		route, err := getter(app)
		if err != nil {
			t.Fatalf("%s route getter: %v", tc.key, err)
		}
		method := strings.SplitN(tc.key, " ", 2)[0]
		req := httptest.NewRequest(method, tc.target, nil)
		if tc.id != "" {
			req.SetPathValue("id", tc.id)
		}
		rec := httptest.NewRecorder()
		route.Handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s as non-superuser = %d, want 403 (body=%q)", tc.key, rec.Code, rec.Body.String())
		}
	}

	// Superuser passes the guard (fails later only because no PG pool is wired).
	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 1, usersLib.RoleSuperuser, true, true
	}, "users", "current_user")
	for _, tc := range journalRoutes {
		getter := routeMap[tc.key]
		route, err := getter(app)
		if err != nil {
			t.Fatalf("%s route getter: %v", tc.key, err)
		}
		method := strings.SplitN(tc.key, " ", 2)[0]
		req := httptest.NewRequest(method, tc.target, nil)
		if tc.id != "" {
			req.SetPathValue("id", tc.id)
		}
		rec := httptest.NewRecorder()
		route.Handler.ServeHTTP(rec, req)
		if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
			t.Fatalf("%s as superuser = %d, should pass auth guard", tc.key, rec.Code)
		}
	}
}
