package lib

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type testActorKey struct{}

func testGuard(_ *core.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor := actorFromHeader(r.Header.Get("X-Test-User"))
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), testActorKey{}, actor)))
	})
}

func actorFromHeader(raw string) usersLib.Actor {
	parts := strings.Split(raw, ":")
	var actor usersLib.Actor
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

func testCurrentUser(ctx context.Context) (int64, string, bool, bool) {
	actor, ok := ctx.Value(testActorKey{}).(usersLib.Actor)
	if !ok || actor.UserID == 0 {
		return 0, "", false, false
	}
	return actor.UserID, actor.Role, actor.Superuser, true
}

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
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("web components routes: %v", err)
	}
	if err := RegisterComponents(app); err != nil {
		t.Fatalf("RegisterComponents: %v", err)
	}
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	if err := codemirror.RegisterComponents(app); err != nil {
		t.Fatalf("codemirror components: %v", err)
	}
	if err := codemirror.SeedDefaultLanguages(app); err != nil {
		t.Fatalf("codemirror languages: %v", err)
	}
	if err := httplib.Register(app, "lariv.users.topbar", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.Raw("")
	})); err != nil {
		t.Fatalf("users topbar fragment: %v", err)
	}
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}
