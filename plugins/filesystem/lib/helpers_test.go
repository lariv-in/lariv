package lib

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

// testActorKey carries the actor that the test guard reads from the X-Test-User header.
type testActorKey struct{}

// testGuard stands in for users.guards.auth. It reads the actor from "X-Test-User: id:role:superuser".
func testGuard(_ *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor := actorFromHeader(r.Header.Get("X-Test-User"))
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), testActorKey{}, actor)))
	})
}

func actorFromHeader(raw string) Actor {
	parts := strings.Split(raw, ":")
	var actor Actor
	if len(parts) > 0 {
		actor.UserID, _ = strconv.ParseInt(parts[0], 10, 64)
	}
	if len(parts) > 1 {
		actor.Role = parts[1]
	}
	if len(parts) > 2 {
		actor.Superuser = parts[2] == "1"
	}
	return actor
}

// testCurrentUser stands in for users.current_user.
func testCurrentUser(ctx context.Context) (int64, string, bool, bool) {
	actor, ok := ctx.Value(testActorKey{}).(Actor)
	if !ok || actor.UserID == 0 {
		return 0, "", false, false
	}
	return actor.UserID, actor.Role, actor.Superuser, true
}

// newTestApp installs the plugin on a bus that has the http_server, migration, dashboard,
// config, and users entries it reads. It does not need a database.
func newTestApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]any{}, "config")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(testGuard, "users", "guards", "auth")
	app.SetItem(testCurrentUser, "users", "current_user")
	SeedExtensions(app)
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	// The users picker, which the owner field links to. lariv.users registers it in production.
	routes["GET /users/select"] = func(*core.App) (httplib.Route, error) {
		return httplib.Route{Method: http.MethodGet, Path: "/users/select", Handler: http.NotFoundHandler()}, nil
	}
	return app
}

// mountRoutes builds a mux from every registered route, the way http_server does.
func mountRoutes(t *testing.T, app *core.App) *http.ServeMux {
	t.Helper()
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		t.Fatal("routes missing")
	}
	mux := http.NewServeMux()
	for name, getter := range *routes {
		if !strings.HasPrefix(name, "GET ") && !strings.HasPrefix(name, "POST ") {
			continue
		}
		route, err := getter(app)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		mux.Handle(route.String(), route.Handler)
	}
	return mux
}

// testModel returns the VNode model that Install registers, built on a bare app.
func testModel(t *testing.T) *pgdb.Model {
	t.Helper()
	app := &core.App{}
	installModel(app)
	m, err := Model(app)
	if err != nil {
		t.Fatal(err)
	}
	return m
}
