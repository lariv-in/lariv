package lib

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const testLoginPath = "/users/login"

var errTestMissingUser = errors.New("missing user")

type roleKey struct{}

// fakeUsers stands in for the users bus services. It is wired through the bus, never imported for behavior.
type fakeUsers struct {
	byPhone     map[string]usersLib.User
	byEmail     map[string]usersLib.User
	passwordSet []string
	sessionsFor []int64
}

func (f *fakeUsers) find(_ context.Context, identifier string) (usersLib.User, bool, error) {
	if strings.Contains(identifier, "@") {
		user, ok := f.byEmail[strings.ToLower(identifier)]
		return user, ok, nil
	}
	user, ok := f.byPhone[identifier]
	return user, ok, nil
}

func (f *fakeUsers) setPassword(_ context.Context, id int64, plain string) (usersLib.User, error) {
	f.passwordSet = append(f.passwordSet, plain)
	for _, user := range f.byPhone {
		if user.ID == id {
			user.PasswordSalt = []byte(plain)
			return user, nil
		}
	}
	return usersLib.User{}, errTestMissingUser
}

func (f *fakeUsers) issueSession(w http.ResponseWriter, _ *http.Request, user usersLib.User) error {
	f.sessionsFor = append(f.sessionsFor, user.ID)
	http.SetCookie(w, &http.Cookie{Name: "auth-token", Value: "stub"})
	return nil
}

// stubGuard mimics users.RequireAuth (required) or users.OptionalAuth. The role comes from
// the X-Test-Role header, and the current_role stub reads it from the request context.
func stubGuard(required bool) func(*core.App, http.Handler) http.Handler {
	return func(_ *core.App, next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role := r.Header.Get("X-Test-Role")
			if required && role == "" {
				w.Header().Set("Location", testLoginPath)
				w.WriteHeader(http.StatusSeeOther)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), roleKey{}, role)))
		})
	}
}

func stubCurrentRole(ctx context.Context) (string, bool, bool) {
	role, _ := ctx.Value(roleKey{}).(string)
	if role == "" {
		return "", false, false
	}
	return role, role == "superuser", true
}

// newTestApp seeds the bus the way the provide phase and the users plugin would, then installs otp.
func newTestApp(t *testing.T, fake *fakeUsers) *core.App {
	t.Helper()
	app := &core.App{}
	app.SetItem(&map[string]any{}, "otp")
	SeedBus(app)

	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	// users owns the login and home pages. Stubs mount them, which also sets the ("users", "home") key.
	mountStub(t, app, "users", "login", testLoginPath)
	app.SetItem(mountStub(t, app, "users", "home", "/users"), "users", "home")
	registry := migration.Registry{}
	app.SetItem(&registry, "migrations")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	app.SetItem(&map[string]any{}, "dashboard", "apps")

	app.SetItem(stubGuard(true), "users", "guards", "auth")
	app.SetItem(stubGuard(false), "users", "guards", "optional_auth")
	app.SetItem(stubCurrentRole, "users", "current_role")
	app.SetItem(&map[string]any{}, "users", "login_links")
	app.SetItem(fake.find, "users", "services", "find_by_identifier")
	app.SetItem(fake.setPassword, "users", "services", "set_password")
	app.SetItem(fake.issueSession, "users", "services", "issue_session")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

// mountStub mounts a route owned by another plugin, so otp can resolve its path. It returns the key.
func mountStub(t *testing.T, app *core.App, owner, name, path string) string {
	t.Helper()
	key, err := httplib.Mount(app, owner, name, http.MethodGet, path, func(*core.App) (http.Handler, error) {
		return http.NotFoundHandler(), nil
	})
	if err != nil {
		t.Fatalf("mount %s.%s: %v", owner, name, err)
	}
	return key
}

// handlerFor resolves a mounted otp route the way the http server does, including its guard.
func handlerFor(t *testing.T, app *core.App, name string) http.Handler {
	t.Helper()
	key, err := httplib.Key(app, routeOwner, name)
	if err != nil {
		t.Fatal(err)
	}
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		t.Fatal("routes missing")
	}
	getter, ok := (*routes)[key]
	if !ok {
		t.Fatalf("missing route %s", key)
	}
	route, err := getter(app)
	if err != nil {
		t.Fatal(err)
	}
	return route.Handler
}

// pathOf returns the path of a mounted otp route.
func pathOf(t *testing.T, app *core.App, name string) string {
	t.Helper()
	path, err := routePath(app, name)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// doRequest sends one request through handler. role "" means anonymous.
func doRequest(handler http.Handler, method, target, role string, form url.Values) *httptest.ResponseRecorder {
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if role != "" {
		req.Header.Set("X-Test-Role", role)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}
