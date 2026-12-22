package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	codemirror "github.com/lariv-in/lariv/plugins/lariv_codemirror/lib"
	grapejs "github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
	migration "github.com/lariv-in/lariv/plugins/migration/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestPostgresRouteCRUDLucenePreferencesAndFSCacheInvalidation(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("WEBSITE_TEST_DSN"))
	if dsn == "" {
		t.Skip("WEBSITE_TEST_DSN not set; skipping Postgres integration test")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	reg := &migration.Registry{}
	app.SetItem(pool, "db", "pg")
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(reg, "migrations")
	app.SetItem(&map[string]any{}, "config")
	app.SetItem(&map[string]any{}, "dashboard", "apps")
	app.SetItem(&map[string]any{}, "web_components")
	app.SetItem(&map[string]any{}, codemirror.BusNamespace, codemirror.LanguagesKey)
	grapejs.SeedBus(app)
	if err := grapejs.SeedDefaults(app); err != nil {
		t.Fatalf("grapejs SeedDefaults: %v", err)
	}
	if err := webcomponents.RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("web components routes: %v", err)
	}
	if err := grapejs.RegisterRoutes(app); err != nil {
		t.Fatalf("grapejs RegisterRoutes: %v", err)
	}
	if src, err := grapejs.ComponentSource(app); err != nil {
		t.Fatalf("grapejs ComponentSource: %v", err)
	} else if err := webcomponents.Register(app, webcomponents.Component{Tag: grapejs.Tag, Source: src}); err != nil {
		t.Fatalf("register lariv-grapejs: %v", err)
	}
	if err := usersLib.Install(app); err != nil {
		t.Fatalf("users Install: %v", err)
	}
	if err := fsLib.Install(app); err != nil {
		t.Fatalf("filesystem Install: %v", err)
	}
	if fsCfg, ok := app.GetItem[*fsLib.FilesystemConfig]("config", "filesystem"); ok && fsCfg != nil {
		fsCfg.LocalDir = t.TempDir()
	}
	SeedExtensions(app)
	if err := RegisterComponents(app); err != nil {
		t.Fatalf("website RegisterComponents: %v", err)
	}
	if err := Install(app); err != nil {
		t.Fatalf("website Install: %v", err)
	}

	// Clean schemas and run migrations for users, filesystem, website in order.
	for _, pluginMig := range *reg {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin tx: %v", err)
		}
		if _, err := tx.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS "+pgx.Identifier{pluginMig.Plugin}.Sanitize()); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("create schema %s: %v", pluginMig.Plugin, err)
		}
		if _, err := tx.Exec(ctx, "SET LOCAL search_path TO "+pgx.Identifier{pluginMig.Plugin}.Sanitize()); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("set search_path %s: %v", pluginMig.Plugin, err)
		}
		for _, m := range pluginMig.Migrations {
			if err := m.Up(ctx, tx); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatalf("migration %s.%s up: %v", pluginMig.Plugin, m.Name, err)
			}
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit %s: %v", pluginMig.Plugin, err)
		}
	}

	pageNode, err := fsCreateFileAt(ctx, app, []string{"site"}, "home.html", strings.NewReader("<h1>PG V1</h1>"))
	if err != nil {
		t.Fatalf("fsCreateFileAt page: %v", err)
	}
	refNode, err := fsCreateFileAt(ctx, app, []string{"site"}, "header.html", strings.NewReader("<header>PG HDR</header>"))
	if err != nil {
		t.Fatalf("fsCreateFileAt header: %v", err)
	}

	created, err := createRoute(ctx, app, "/pg-home", pageNode.ID, true, "p_website.default", []int64{refNode.ID})
	if err != nil {
		t.Fatalf("createRoute: %v", err)
	}

	res, err := listRoutes(ctx, app, ListRoutesFilter{Query: "path:/pg-home AND is_active:true"})
	if err != nil || len(res.Routes) != 1 || res.Routes[0].ID != created.ID {
		t.Fatalf("listRoutes Lucene = (%+v, %v)", res, err)
	}

	cache := CacheFromApp(app)
	cr, ok := cache.Match(ctx, "/pg-home")
	if !ok || cr.Route.ID != created.ID {
		t.Fatalf("cache.Match(/pg-home) = (%v, %+v)", ok, cr)
	}

	if err := fsReplaceContent(ctx, app, pageNode.ID, strings.NewReader("<h1>PG V2</h1>")); err != nil {
		t.Fatalf("fsReplaceContent: %v", err)
	}
	cr2, ok := cache.Match(ctx, "/pg-home")
	if !ok || cr2.BaseTmpl == nil {
		t.Fatalf("expected cache reload after fsReplaceContent")
	}

	if _, err := savePreferences(ctx, app, &refNode.ID, nil); err != nil {
		t.Fatalf("savePreferences: %v", err)
	}
	cache.Clear()
	if _, ok := cache.GetCached(created.ID); ok {
		t.Fatal("expected cache.Clear to evict cached route")
	}
	reqRefresh := httptest.NewRequest(http.MethodPost, "/dashboard/website/preferences", strings.NewReader("action=refresh_website"))
	reqRefresh.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqRefresh.Header.Set("X-Test-User", "1:admin:0")
	reqRefresh.Header.Set("Sec-Fetch-Dest", "empty")
	recRefresh := httptest.NewRecorder()
	buildTestMux(t, app).ServeHTTP(recRefresh, reqRefresh)
	if recRefresh.Code != http.StatusOK || !strings.Contains(recRefresh.Body.String(), "Website cache refreshed.") {
		t.Fatalf("POST /dashboard/website/preferences refresh = (%d, %s)", recRefresh.Code, recRefresh.Body.String())
	}
	if _, ok := cache.GetCached(created.ID); !ok {
		t.Fatal("expected Refresh Website to reload active route into cache")
	}
	if _, err := updateRouteTheme(ctx, app, created.ID, CustomThemeID); err != nil {
		t.Fatalf("updateRouteTheme: %v", err)
	}
	proj := `{"pages":[{"name":"Page"}]}`
	if _, err := updateRouteProject(ctx, app, created.ID, &proj); err != nil {
		t.Fatalf("updateRouteProject: %v", err)
	}

	// Verify directory route CRUD, list_descendants, and live serving via Postgres.
	dirIndexNode, err := fsCreateFileAt(ctx, app, []string{"pg-site"}, "index.html", strings.NewReader("<h1>PG Dir Index</h1>"))
	if err != nil {
		t.Fatalf("fsCreateFileAt pg-site/index.html: %v", err)
	}
	if _, err := fsCreateFileAt(ctx, app, []string{"pg-site"}, "$slug.html", strings.NewReader("<h1>PG Param: {{ .path_params.slug }}</h1>")); err != nil {
		t.Fatalf("fsCreateFileAt pg-site/$slug.html: %v", err)
	}
	dirNode, err := fsGetByPath(ctx, app, "/pg-site")
	if err != nil || !dirNode.IsDirectory {
		t.Fatalf("fsGetByPath(/pg-site) = (%+v, %v)", dirNode, err)
	}
	desc, err := fsListDescendants(ctx, app, dirNode.ID)
	if err != nil || len(desc) < 2 {
		t.Fatalf("fsListDescendants(/pg-site) = (%+v, %v)", desc, err)
	}
	dirRoute, err := createRoute(ctx, app, "/pg-site", dirNode.ID, true, "", nil, RouteOptions{
		RouteType:    RouteTypeDirectory,
		IndexVNodeID: &dirIndexNode.ID,
		SPAMode:      true,
		PrettyURLs:   true,
	})
	if err != nil {
		t.Fatalf("createRoute directory: %v", err)
	}
	loadedDir, err := getRoute(ctx, app, dirRoute.ID)
	if err != nil || loadedDir.RouteType != RouteTypeDirectory || !loadedDir.SPAMode || !loadedDir.PrettyURLs || loadedDir.IndexVNodeID == nil || *loadedDir.IndexVNodeID != dirIndexNode.ID {
		t.Fatalf("getRoute directory = (%+v, %v)", loadedDir, err)
	}
	recDirParam := httptest.NewRecorder()
	buildTestMux(t, app).ServeHTTP(recDirParam, httptest.NewRequest(http.MethodGet, "/pg-site/hello", nil))
	if recDirParam.Code != http.StatusOK || !strings.Contains(recDirParam.Body.String(), "PG Param: hello") {
		t.Fatalf("GET /pg-site/hello = (%d, %s)", recDirParam.Code, recDirParam.Body.String())
	}
	if err := deleteRoute(ctx, app, dirRoute.ID); err != nil {
		t.Fatalf("deleteRoute directory: %v", err)
	}

	if err := deleteRoute(ctx, app, created.ID); err != nil {
		t.Fatalf("deleteRoute: %v", err)
	}
	if _, ok := cache.Match(ctx, "/pg-home"); ok {
		t.Fatal("expected deleted route evicted from DB cache")
	}
}
