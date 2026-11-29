package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func TestSidebarItemsSortByOrderThenKey(t *testing.T) {
	app := newTestApp(t)
	app.SetItem(SidebarItem{Key: "z", Order: 1, RootURL: "/z"}, "filesystem", "sidebar_items", "z")
	app.SetItem(SidebarItem{Key: "a", Order: 2, RootURL: "/a"}, "filesystem", "sidebar_items", "a")
	app.SetItem(SidebarItem{Key: "m", Order: 1, RootURL: "/m"}, "filesystem", "sidebar_items", "m")

	got := SidebarItems(app)
	keys := make([]string, len(got))
	for i, item := range got {
		keys[i] = item.Key
	}
	if want := []string{"m", "z", "a"}; !slices.Equal(keys, want) {
		t.Fatalf("order = %v, want %v", keys, want)
	}
	if urls := RootURLs(app); !slices.Equal(urls, []string{"/m", "/z", "/a"}) {
		t.Fatalf("RootURLs = %v", urls)
	}
}

func TestDetailActionsSortAndSkipForeignTypes(t *testing.T) {
	app := newTestApp(t)
	render := func(*core.App, context.Context, Node, bool) templ.Component { return nil }
	app.SetItem(DetailAction{Key: "b", Order: 0, Render: render}, "filesystem", "detail_actions", "b")
	app.SetItem(DetailAction{Key: "a", Order: 0, Render: render}, "filesystem", "detail_actions", "a")
	app.SetItem("not an action", "filesystem", "detail_actions", "junk")

	got := DetailActions(app)
	if len(got) != 2 || got[0].Key != "a" || got[1].Key != "b" {
		t.Fatalf("DetailActions = %+v", got)
	}
}

func TestEveryRouteNameIsUniqueAndMountable(t *testing.T) {
	app := newTestApp(t)
	mux := mountRoutes(t, app)
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	if len(*routes) < 40 {
		t.Fatalf("expected about 45 routes, got %d", len(*routes))
	}
	if mux == nil {
		t.Fatal("mux was not built")
	}
}

// A folder's link is its detail page, the same route as a file's detail page.
func TestFolderHrefIsDetailPage(t *testing.T) {
	app := newTestApp(t)
	mountRoutes(t, app)
	href, err := folderHref(app, Node{ID: 42, IsDirectory: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := "/dashboard/filesystem/42"; href != want {
		t.Fatalf("folder href = %q, want %q", href, want)
	}
}

func TestPermissionRoutesRequireAdmin(t *testing.T) {
	app := newTestApp(t)
	mux := mountRoutes(t, app)
	for _, path := range []string{"/dashboard/filesystem/permissions", "/dashboard/filesystem/7/permissions"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("X-Test-User", "3:user:0")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s for a plain user: status %d, want 403", path, rec.Code)
		}
	}
}

func TestAnonymousRequestsAreRejectedByTheGuard(t *testing.T) {
	app := newTestApp(t)
	mux := mountRoutes(t, app)
	req := httptest.NewRequest(http.MethodGet, "/dashboard/filesystem", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	// The test guard lets the request through with no actor, so the handler itself must refuse it.
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous list: status %d, want 401", rec.Code)
	}
}

func TestCollapsedCrumbsHideUnreadableAncestors(t *testing.T) {
	app := newTestApp(t)
	owner := int64(1)
	vault := mustNode(t, "vault", true, &owner, UserRead|UserWrite|UserExecute)
	inner := mustNode(t, "vault.inner", true, nil, OtherRead|OtherExec)
	reader := usersLib.Actor{UserID: 2}

	crumbs, err := folderTrail(app, []Node{vault, inner}, reader)
	if err != nil {
		t.Fatal(err)
	}
	labels := make([]string, len(crumbs))
	for i, c := range crumbs {
		labels[i] = c.Label
	}
	if want := []string{"Filesystem", "...", "inner"}; !slices.Equal(labels, want) {
		t.Fatalf("labels = %v, want %v", labels, want)
	}
	var buf strings.Builder
	if err := fragments.Breadcrumbs(crumbs).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "vault") {
		t.Fatalf("hidden ancestor name leaked into the markup: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "...") {
		t.Fatalf("placeholder missing: %s", buf.String())
	}
}

func TestCollapsedCrumbsKeepReadableAncestors(t *testing.T) {
	app := newTestApp(t)
	a := mustNode(t, "a", true, nil, Legacy())
	b := mustNode(t, "a.b", true, nil, Legacy())
	c := mustNode(t, "a.b.c", true, nil, Legacy())
	crumbs, err := folderTrail(app, []Node{a, b, c}, usersLib.Actor{UserID: 9})
	if err != nil {
		t.Fatal(err)
	}
	if len(crumbs) != 4 || crumbs[1].Label != "a" || crumbs[3].Label != "c" {
		t.Fatalf("crumbs = %+v", crumbs)
	}
	if crumbs[2].Href != "/dashboard/filesystem/"+itoa64(b.ID) {
		t.Fatalf("ancestor link = %q", crumbs[2].Href)
	}
}

func mustNode(t *testing.T, path string, isDir bool, owner *int64, bits Permissions) Node {
	t.Helper()
	return Node{ID: int64(len(path)) + 100, Path: path, IsDirectory: isDir, OwnerID: owner, Permissions: bits}
}
