package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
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

func TestHolidayRoutesSuperuserOnly(t *testing.T) {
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
	for _, name := range []string{AllowView, AllowMutate, AllowImport} {
		if err := usersLib.GrantAllowlist(app, name, "employee"); err != nil {
			t.Fatal(err)
		}
	}

	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 42, "employee", false, true
	}, "users", "current_user")

	for _, spec := range routes {
		key := spec.method + " " + spec.path
		getter, ok := routeMap[key]
		if !ok {
			t.Fatalf("missing route %q", key)
		}
		route, err := getter(app)
		if err != nil {
			t.Fatalf("%s route getter: %v", key, err)
		}
		target := strings.ReplaceAll(spec.path, "{id}", "1")
		req := httptest.NewRequest(spec.method, target, nil)
		if strings.Contains(spec.path, "{id}") {
			req.SetPathValue("id", "1")
		}
		rec := httptest.NewRecorder()
		route.Handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s as non-superuser = %d, want 403 (body=%q)", key, rec.Code, rec.Body.String())
		}
	}

	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 1, usersLib.RoleSuperuser, true, true
	}, "users", "current_user")

	for _, spec := range routes {
		key := spec.method + " " + spec.path
		getter := routeMap[key]
		route, err := getter(app)
		if err != nil {
			t.Fatalf("%s route getter: %v", key, err)
		}
		target := strings.ReplaceAll(spec.path, "{id}", "1")
		req := httptest.NewRequest(spec.method, target, nil)
		if strings.Contains(spec.path, "{id}") {
			req.SetPathValue("id", "1")
		}
		rec := httptest.NewRecorder()
		route.Handler.ServeHTTP(rec, req)
		if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
			t.Fatalf("%s as superuser = %d, should pass auth guard", key, rec.Code)
		}
	}
}
