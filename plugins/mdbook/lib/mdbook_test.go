package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	larivmdbook "github.com/lariv-in/lariv/plugins/lariv_mdbook/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
	"github.com/spf13/cobra"
)

func TestPathsHelpers(t *testing.T) {
	if got, err := NormalizePrefix("/book/"); err != nil || got != "/book" {
		t.Fatalf("NormalizePrefix(/book/) = %q, %v", got, err)
	}
	if got, err := NormalizePrefix("/"); err != nil || got != "/" {
		t.Fatalf("NormalizePrefix(/) = %q, %v", got, err)
	}
	if _, err := NormalizePrefix("/../book"); err == nil {
		t.Fatal("expected error for parent segment")
	}
	if got := BookFileURL("/book", "css/book.css"); got != "/book/css/book.css" {
		t.Fatalf("BookFileURL = %q", got)
	}
	if got := BookFileURL("/", "index.html"); got != "/index.html" {
		t.Fatalf("BookFileURL root = %q", got)
	}
	if got := SiteURL("/book"); got != "/book/" {
		t.Fatalf("SiteURL = %q", got)
	}
	if !RouteUnderPrefix("/book", "/book/intro.html") || RouteUnderPrefix("/book", "/other") {
		t.Fatal("RouteUnderPrefix failed")
	}
	redir := EntryRedirectHTML("/book/index.html")
	if !strings.Contains(redir, "url=/book/index.html") || !strings.Contains(redir, `location.replace("/book/index.html")`) {
		t.Fatalf("unexpected redirect html: %s", redir)
	}
}

func TestBuildSyncTreeAndOverlap(t *testing.T) {
	tree := buildSyncTree([]larivmdbook.File{
		{Path: "index.html", Data: []byte("home")},
		{Path: "css/book.css", Data: []byte("body{}")},
		{Path: "guide/install.html", Data: []byte("install")},
	})
	if len(tree) != 3 {
		t.Fatalf("got %d root entries, want 3 (css, guide, index.html)", len(tree))
	}
	if !pathsOverlap("a.b", "a.b.c") || !pathsOverlap("a.b", "a.b") || pathsOverlap("a.b", "a.bc") {
		t.Fatal("pathsOverlap failed")
	}
}

func TestMDBookRoutesAuthAndCLI(t *testing.T) {
	app := &core.App{}
	app.SetItem(&map[string]core.AppGetter[httplib.Route]{}, "routes")
	app.SetItem(&map[string]httplib.HTMLFrag{}, "html_frags")
	app.SetItem(&migration.Registry{}, "migrations")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	cmds := map[string]*cobra.Command{}
	app.SetItem(&cmds, "commands")
	webcomponents.SeedTopbarButtons(app)
	webcomponents.SeedHeadNodes(app)
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	if err := usersLib.InstallRoleCatalog(app); err != nil {
		t.Fatalf("InstallRoleCatalog: %v", err)
	}
	app.SetItem(func(_ *core.App, next http.Handler) http.Handler { return next }, "users", "guards", "auth")
	app.SetItem(func(context.Context) (int64, string, bool, bool) { return 1, usersLib.RoleUnassigned, false, true }, "users", "current_user")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	routes, _ := app.GetItem[*map[string]core.AppGetter[httplib.Route]]("routes")
	rt, err := (*routes)["GET /dashboard/mdbook/preferences"](app)
	if err != nil {
		t.Fatalf("resolve route: %v", err)
	}
	rec := httptest.NewRecorder()
	rt.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dashboard/mdbook/preferences", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-superuser status = %d, want 403", rec.Code)
	}

	regCmds, _ := app.GetItem[*map[string]*cobra.Command]("commands")
	if _, ok := (*regCmds)["mdbook-build"]; !ok {
		t.Fatalf("expected mdbook-build CLI command to be registered, got %v", *regCmds)
	}
}
