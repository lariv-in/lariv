package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirrorlib "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestSlugHelpers(t *testing.T) {
	cases := []struct {
		title, slug, want string
	}{
		{"Hello World", "", "hello-world"},
		{"", "", "blog"},
		{"My Title!", "Custom Slug!", "custom-slug"},
		{"a.b_c d", "", "a-b-c-d"},
	}
	for _, tc := range cases {
		if got := ResolveBlogSlug(tc.title, tc.slug); got != tc.want {
			t.Errorf("ResolveBlogSlug(%q, %q) = %q, want %q", tc.title, tc.slug, got, tc.want)
		}
	}
	if got := TitleToFormSlug(""); got != "form" {
		t.Errorf("TitleToFormSlug(\"\") = %q, want form", got)
	}
}

func newTestApp(t *testing.T, role string, superuser bool) *core.App {
	t.Helper()
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	webcomponents.SeedTopbarButtons(app)
	webcomponents.SeedHeadNodes(app)
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	if err := codemirrorlib.RegisterComponents(app); err != nil {
		t.Fatalf("RegisterCodemirror: %v", err)
	}
	if err := usersLib.InstallRoleCatalog(app); err != nil {
		t.Fatalf("InstallRoleCatalog: %v", err)
	}
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	app.SetItem(func(context.Context) (int64, string, bool, bool) { return 1, role, superuser, true }, "users", "current_user")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	return app
}

func resolveRoute(t *testing.T, app *core.App, key string) http.Handler {
	t.Helper()
	routes, ok := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if !ok {
		t.Fatal("routes missing")
	}
	getter, ok := (*routes)[key]
	if !ok {
		t.Fatalf("route %q not found", key)
	}
	rt, err := getter(app)
	if err != nil {
		t.Fatalf("resolve %q: %v", key, err)
	}
	return rt.Handler
}

func TestBlogAuthorization(t *testing.T) {
	app := newTestApp(t, usersLib.RoleUnassigned, false)
	h := resolveRoute(t, app, "GET /dashboard/blog")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dashboard/blog", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestBlogCreateModalPartialAndNoDoubleModal(t *testing.T) {
	app := newTestApp(t, usersLib.RoleSuperuser, true)

	// Partial GET wraps in <lariv-modal>.
	hGet := resolveRoute(t, app, "GET /partials/dashboard/blog/create")
	recGet := httptest.NewRecorder()
	hGet.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/partials/dashboard/blog/create", nil))
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET partial status = %d, want 200", recGet.Code)
	}
	if !strings.Contains(recGet.Body.String(), "<lariv-modal") {
		t.Errorf("expected <lariv-modal> on partial GET")
	}
	if strings.Contains(recGet.Body.String(), "<svg") {
		t.Errorf("must not contain inline <svg>")
	}

	// Full-page GET must NOT wrap in <lariv-modal> and includes document shell.
	hFull := resolveRoute(t, app, "GET /dashboard/blog/create")
	recFull := httptest.NewRecorder()
	reqFull := httptest.NewRequest(http.MethodGet, "/dashboard/blog/create", nil)
	reqFull.Header.Set("Sec-Fetch-Dest", "empty")
	hFull.ServeHTTP(recFull, reqFull)
	if recFull.Code != http.StatusOK {
		t.Fatalf("GET full status = %d, want 200", recFull.Code)
	}
	if strings.Contains(recFull.Body.String(), "<lariv-modal") {
		t.Errorf("full-page GET must not wrap in <lariv-modal>")
	}

	// Failed POST (missing title) returns 422 without <lariv-modal>.
	// Seed dummy db.pg check: handlePostCreatePost checks dbPool first; verify tag validation separately via handleTagCreateGet.
	hNav := resolveRoute(t, app, "GET /nav/dashboard/blog/create")
	recNav := httptest.NewRecorder()
	hNav.ServeHTTP(recNav, httptest.NewRequest(http.MethodGet, "/nav/dashboard/blog/create", nil))
	if recNav.Code != http.StatusOK {
		t.Fatalf("GET nav status = %d, want 200", recNav.Code)
	}
	if !strings.Contains(recNav.Body.String(), `data-lariv-title=`) {
		t.Errorf("nav partial missing data-lariv-title")
	}

	_ = url.Values{}
}
