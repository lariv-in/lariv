package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
)

func TestDirectoryRouteServingAssetsPrettyURLsAndSPA(t *testing.T) {
	app, fs := newTestApp(t)
	cache := CacheFromApp(app)
	cache.SeedTestRoutes()
	mux := buildTestMux(t, app)

	siteDir := fs.putDir("/sites/docs")
	fs.putFile("/sites/docs/index.html", `<h1>Docs Home</h1>`)
	fs.putFile("/sites/docs/about.html", `<h1>About Docs</h1>`)
	fs.putDir("/sites/docs/guide")
	fs.putFile("/sites/docs/guide/index.html", `<h1>Guide Index</h1>`)
	fs.putDir("/sites/docs/assets")
	fs.putFile("/sites/docs/assets/app.js", `console.log("{{ keep_literal }}");`)
	fs.putFile("/sites/docs/assets/style.css", `body::after { content: "{{ keep_literal }}"; }`)
	fs.putFile("/sites/docs/assets/data.json", `{"tpl":"{{ keep_literal }}"}`)
	fs.putFile("/sites/docs/assets/logo.svg", `<svg xmlns="http://www.w3.org/2000/svg"></svg>`)
	fs.putFile("/sites/docs/assets/module.mjs", `export const x = "{{ keep_literal }}";`)
	fs.putFile("/sites/docs/assets/mod.wasm", `WASM`)

	cache.UpsertRoute(context.Background(), DBRoute{
		ID:         1,
		Path:       "/docs",
		PageID:     siteDir.ID,
		IsActive:   true,
		RouteType:  RouteTypeDirectory,
		PrettyURLs: true,
		SPAMode:    false,
	}, nil)

	// Base path with and without trailing slash serves index.html
	for _, target := range []string{"/docs", "/docs/"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<h1>Docs Home</h1>") {
			t.Fatalf("GET %s = (%d, %s)", target, rec.Code, rec.Body.String())
		}
	}

	// Segment boundary: /docs2 must NOT match /docs
	recBoundary := httptest.NewRecorder()
	mux.ServeHTTP(recBoundary, httptest.NewRequest(http.MethodGet, "/docs2", nil))
	if recBoundary.Code != http.StatusNotFound {
		t.Fatalf("GET /docs2 = %d, want 404", recBoundary.Code)
	}

	// Pretty URLs: /docs/about -> about.html, /docs/guide -> guide/index.html
	recAbout := httptest.NewRecorder()
	mux.ServeHTTP(recAbout, httptest.NewRequest(http.MethodGet, "/docs/about", nil))
	if recAbout.Code != http.StatusOK || !strings.Contains(recAbout.Body.String(), "<h1>About Docs</h1>") {
		t.Fatalf("GET /docs/about = (%d, %s)", recAbout.Code, recAbout.Body.String())
	}
	recGuide := httptest.NewRecorder()
	mux.ServeHTTP(recGuide, httptest.NewRequest(http.MethodGet, "/docs/guide", nil))
	if recGuide.Code != http.StatusOK || !strings.Contains(recGuide.Body.String(), "<h1>Guide Index</h1>") {
		t.Fatalf("GET /docs/guide = (%d, %s)", recGuide.Code, recGuide.Body.String())
	}

	// Static assets served raw (no template execution) with inferred Content-Type
	assetCases := []struct {
		url      string
		wantCT   string
		wantBody string
	}{
		{"/docs/assets/app.js", "javascript", "{{ keep_literal }}"},
		{"/docs/assets/style.css", "text/css", "{{ keep_literal }}"},
		{"/docs/assets/data.json", "application/json", "{{ keep_literal }}"},
		{"/docs/assets/logo.svg", "image/svg+xml", "<svg"},
		{"/docs/assets/module.mjs", "javascript", "{{ keep_literal }}"},
		{"/docs/assets/mod.wasm", "application/wasm", "WASM"},
	}
	for _, tc := range assetCases {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.url, nil))
		ct := rec.Header().Get("Content-Type")
		if rec.Code != http.StatusOK || !strings.Contains(ct, tc.wantCT) || !strings.Contains(rec.Body.String(), tc.wantBody) {
			t.Fatalf("GET %s = (code=%d, ct=%q, body=%q)", tc.url, rec.Code, ct, rec.Body.String())
		}
	}

	// Missing path returns 404 when SPA mode is off
	rec404 := httptest.NewRecorder()
	mux.ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "/docs/missing/route", nil))
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("GET /docs/missing/route without SPA = %d, want 404", rec404.Code)
	}

	// Disable pretty URLs: /docs/about -> 404, /docs/about.html -> 200
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:         1,
		Path:       "/docs",
		PageID:     siteDir.ID,
		IsActive:   true,
		RouteType:  RouteTypeDirectory,
		PrettyURLs: false,
		SPAMode:    false,
	}, nil)
	recNoPretty := httptest.NewRecorder()
	mux.ServeHTTP(recNoPretty, httptest.NewRequest(http.MethodGet, "/docs/about", nil))
	if recNoPretty.Code != http.StatusNotFound {
		t.Fatalf("GET /docs/about with pretty_urls=false = %d, want 404", recNoPretty.Code)
	}
	recExactHTML := httptest.NewRecorder()
	mux.ServeHTTP(recExactHTML, httptest.NewRequest(http.MethodGet, "/docs/about.html", nil))
	if recExactHTML.Code != http.StatusOK || !strings.Contains(recExactHTML.Body.String(), "<h1>About Docs</h1>") {
		t.Fatalf("GET /docs/about.html = (%d, %s)", recExactHTML.Code, recExactHTML.Body.String())
	}

	// Custom index_vnode_id + SPA mode serves custom index for base path and unknown paths
	customIndex := fs.putFile("/shared/custom-index.html", `<h1>Custom SPA Index</h1>`)
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:           1,
		Path:         "/docs",
		PageID:       siteDir.ID,
		IsActive:     true,
		RouteType:    RouteTypeDirectory,
		IndexVNodeID: &customIndex.ID,
		PrettyURLs:   true,
		SPAMode:      true,
	}, nil)
	for _, target := range []string{"/docs", "/docs/nonexistent/client/view", "/docs/missing.js"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<h1>Custom SPA Index</h1>") {
			t.Fatalf("SPA GET %s = (%d, %s)", target, rec.Code, rec.Body.String())
		}
	}
}

func TestDirectoryRouteDynamicParamsAndPrecedenceAndInvalidation(t *testing.T) {
	app, fs := newTestApp(t)
	cache := CacheFromApp(app)
	cache.SeedTestRoutes()
	mux := buildTestMux(t, app)

	rootDir := fs.putDir("/site")
	fs.putFile("/site/index.html", `<h1>Root Index</h1>`)
	fs.putDir("/site/blog")
	postTmpl := fs.putFile("/site/blog/$slug.html", `<article>Post={{ .path_params.slug }}</article>`)
	fs.putFile("/site/blog/pinned.html", `<article>Pinned Static</article>`)
	fs.putDir("/site/$lang")
	fs.putFile("/site/$lang/$section.html", `<div>{{ .path_params.lang }}:{{ .path_params.section }}</div>`)

	subDir := fs.putDir("/subsite")
	fs.putFile("/subsite/index.html", `<h1>Subsite</h1>`)
	exactPage := fs.putFile("/pages/special.html", `<h1>Exact Override</h1>`)
	wildPage := fs.putFile("/pages/wild.html", `<h1>Wildcard Fallback</h1>`)

	cache.UpsertRoute(context.Background(), DBRoute{
		ID:         1,
		Path:       "/",
		PageID:     rootDir.ID,
		IsActive:   true,
		RouteType:  RouteTypeDirectory,
		PrettyURLs: true,
	}, nil)
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:         2,
		Path:       "/sub",
		PageID:     subDir.ID,
		IsActive:   true,
		RouteType:  RouteTypeDirectory,
		PrettyURLs: true,
	}, nil)
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:        3,
		Path:      "/sub/special",
		PageID:    exactPage.ID,
		IsActive:  true,
		RouteType: RouteTypePage,
	}, nil)
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:        4,
		Path:      "/blog/*",
		PageID:    wildPage.ID,
		IsActive:  true,
		RouteType: RouteTypePage,
	}, nil)

	// Directory route at "/" serves index.html via GET /{$}
	recHome := httptest.NewRecorder()
	mux.ServeHTTP(recHome, httptest.NewRequest(http.MethodGet, "/", nil))
	if recHome.Code != http.StatusOK || !strings.Contains(recHome.Body.String(), "<h1>Root Index</h1>") {
		t.Fatalf("GET / = (%d, %s)", recHome.Code, recHome.Body.String())
	}

	// Longest-prefix directory route (/sub beats /) and exact page route (/sub/special beats /sub)
	recSub := httptest.NewRecorder()
	mux.ServeHTTP(recSub, httptest.NewRequest(http.MethodGet, "/sub", nil))
	if recSub.Code != http.StatusOK || !strings.Contains(recSub.Body.String(), "<h1>Subsite</h1>") {
		t.Fatalf("GET /sub = (%d, %s)", recSub.Code, recSub.Body.String())
	}
	recExact := httptest.NewRecorder()
	mux.ServeHTTP(recExact, httptest.NewRequest(http.MethodGet, "/sub/special", nil))
	if recExact.Code != http.StatusOK || !strings.Contains(recExact.Body.String(), "<h1>Exact Override</h1>") {
		t.Fatalf("GET /sub/special = (%d, %s)", recExact.Code, recExact.Body.String())
	}

	// Directory route at "/" takes precedence over wildcard "/blog/*"
	recPost := httptest.NewRecorder()
	mux.ServeHTTP(recPost, httptest.NewRequest(http.MethodGet, "/blog/hello-world", nil))
	if recPost.Code != http.StatusOK || !strings.Contains(recPost.Body.String(), "Post=hello-world") {
		t.Fatalf("GET /blog/hello-world = (%d, %s)", recPost.Code, recPost.Body.String())
	}

	// Static file wins over $<param>.html in same directory
	recPinned := httptest.NewRecorder()
	mux.ServeHTTP(recPinned, httptest.NewRequest(http.MethodGet, "/blog/pinned", nil))
	if recPinned.Code != http.StatusOK || !strings.Contains(recPinned.Body.String(), "Pinned Static") {
		t.Fatalf("GET /blog/pinned = (%d, %s)", recPinned.Code, recPinned.Body.String())
	}

	// Multi-segment dynamic params (/$lang/$section.html)
	recMulti := httptest.NewRecorder()
	mux.ServeHTTP(recMulti, httptest.NewRequest(http.MethodGet, "/en/pricing", nil))
	if recMulti.Code != http.StatusOK || !strings.Contains(recMulti.Body.String(), "en:pricing") {
		t.Fatalf("GET /en/pricing = (%d, %s)", recMulti.Code, recMulti.Body.String())
	}

	// Literal "$slug.html" is not exposed as a static unparameterized route? Wait: /blog/$slug.html
	// matches pattern with slug="$slug" or raw check — ensure traversal is always blocked directly.
	if res := cache.byID[1].DirIndex.resolve("../secret.txt", true, true); res.found {
		t.Fatalf("expected traversal path to be rejected, got %+v", res)
	}

	// Editing an existing template file invalidates and reloads directory template cache
	if err := fsReplaceContent(context.Background(), app, postTmpl.ID, strings.NewReader(`<article>Updated={{ .path_params.slug }}</article>`)); err != nil {
		t.Fatalf("fsReplaceContent postTmpl: %v", err)
	}
	recPostV2 := httptest.NewRecorder()
	mux.ServeHTTP(recPostV2, httptest.NewRequest(http.MethodGet, "/blog/hello-world", nil))
	if recPostV2.Code != http.StatusOK || !strings.Contains(recPostV2.Body.String(), "Updated=hello-world") {
		t.Fatalf("GET /blog/hello-world after edit = (%d, %s)", recPostV2.Code, recPostV2.Body.String())
	}

	// Creating a new file inside the directory triggers invalidation and becomes immediately reachable
	if _, err := fsCreateFileAt(context.Background(), app, []string{"site"}, "fresh.html", strings.NewReader(`<h1>Fresh Page</h1>`)); err != nil {
		t.Fatalf("fsCreateFileAt fresh.html: %v", err)
	}
	recFresh := httptest.NewRecorder()
	mux.ServeHTTP(recFresh, httptest.NewRequest(http.MethodGet, "/fresh", nil))
	if recFresh.Code != http.StatusOK || !strings.Contains(recFresh.Body.String(), "<h1>Fresh Page</h1>") {
		t.Fatalf("GET /fresh after create = (%d, %s)", recFresh.Code, recFresh.Body.String())
	}

	// Raw theme bypasses html/template execution even on .html files
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:         2,
		Path:       "/sub",
		PageID:     subDir.ID,
		IsActive:   true,
		RouteType:  RouteTypeDirectory,
		Theme:      RawFileTheme,
		PrettyURLs: true,
	}, nil)
	if _, err := fsCreateFileAt(context.Background(), app, []string{"subsite"}, "raw.html", strings.NewReader(`<div>{{ raw_literal }}</div>`)); err != nil {
		t.Fatalf("fsCreateFileAt subsite/raw.html: %v", err)
	}
	recRaw := httptest.NewRecorder()
	mux.ServeHTTP(recRaw, httptest.NewRequest(http.MethodGet, "/sub/raw", nil))
	if recRaw.Code != http.StatusOK || !strings.Contains(recRaw.Body.String(), "{{ raw_literal }}") {
		t.Fatalf("GET /sub/raw (theme=raw) = (%d, %s)", recRaw.Code, recRaw.Body.String())
	}
}

func TestDirectoryRouteAdminCreateFormValidation(t *testing.T) {
	app, fs := newTestApp(t)
	mux := buildTestMux(t, app)

	fileNode := fs.putFile("/docs/index.html", "<h1>hi</h1>")
	dirNode := fs.putDir("/docs")

	// Reject a file selected as directory_id
	reqBadDir := httptest.NewRequest(http.MethodPost, "/dashboard/website/create", strings.NewReader("path=/bad&page_source=directory&directory_id="+itoa64(fileNode.ID)+"&is_active=on&pretty_urls=on"))
	reqBadDir.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqBadDir.Header.Set("X-Test-User", "1:admin:0")
	recBadDir := httptest.NewRecorder()
	mux.ServeHTTP(recBadDir, reqBadDir)
	if recBadDir.Code != http.StatusUnprocessableEntity || !strings.Contains(recBadDir.Body.String(), "Directory must be a valid folder") {
		t.Fatalf("bad directory_id = (%d, %s)", recBadDir.Code, recBadDir.Body.String())
	}

	// Reject a directory selected as index_vnode_id
	reqBadIdx := httptest.NewRequest(http.MethodPost, "/dashboard/website/create", strings.NewReader("path=/bad&page_source=directory&directory_id="+itoa64(dirNode.ID)+"&index_vnode_id="+itoa64(dirNode.ID)+"&is_active=on&pretty_urls=on"))
	reqBadIdx.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqBadIdx.Header.Set("X-Test-User", "1:admin:0")
	recBadIdx := httptest.NewRecorder()
	mux.ServeHTTP(recBadIdx, reqBadIdx)
	if recBadIdx.Code != http.StatusUnprocessableEntity || !strings.Contains(recBadIdx.Body.String(), "Index File must be a valid file") {
		t.Fatalf("bad index_vnode_id = (%d, %s)", recBadIdx.Code, recBadIdx.Body.String())
	}

	// Create form modal includes Directory tab and controls
	reqForm := httptest.NewRequest(http.MethodGet, "/partials/dashboard/website/create", nil)
	reqForm.Header.Set("X-Test-User", "1:admin:0")
	recForm := httptest.NewRecorder()
	mux.ServeHTTP(recForm, reqForm)
	body := recForm.Body.String()
	for _, want := range []string{
		`lariv-website-page-source`,
		`name="path"`,
		`name="page_source"`,
		`slot="existing"`,
		`name="page_id"`,
		`slot="create"`,
		`name="new_page_name"`,
		`slot="directory"`,
		`name="directory_id"`,
		`name="index_vnode_id"`,
		`name="spa_mode"`,
		`name="pretty_urls"`,
		`name="references"`,
		`name="is_active"`,
		`name="theme"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in create form modal: %s", want, body)
		}
	}

	// Shared parser handles switching modes identically for create and edit flows
	reqSwitchToDir := httptest.NewRequest(http.MethodPost, "/dashboard/website/1/edit", strings.NewReader("path=/moved&page_source=directory&directory_id="+itoa64(dirNode.ID)+"&index_vnode_id="+itoa64(fileNode.ID)+"&spa_mode=on&pretty_urls=on&is_active=on"))
	reqSwitchToDir.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_ = parseRequestForm(reqSwitchToDir)
	parsedDir := parseAndValidateRouteForm(context.Background(), app, reqSwitchToDir)
	if parsedDir.input.errMsg != "" || parsedDir.input.routeType != RouteTypeDirectory || parsedDir.resolvedPageID != dirNode.ID || !parsedDir.input.spaMode || !parsedDir.input.prettyURLs || parsedDir.input.indexID == nil || *parsedDir.input.indexID != fileNode.ID {
		t.Fatalf("switch to directory failed: %+v", parsedDir)
	}

	reqSwitchToPage := httptest.NewRequest(http.MethodPost, "/dashboard/website/1/edit", strings.NewReader("path=/moved&page_source=existing&page_id="+itoa64(fileNode.ID)+"&index_vnode_id="+itoa64(fileNode.ID)+"&spa_mode=on&is_active=on"))
	reqSwitchToPage.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_ = parseRequestForm(reqSwitchToPage)
	parsedPage := parseAndValidateRouteForm(context.Background(), app, reqSwitchToPage)
	if parsedPage.input.errMsg != "" || parsedPage.input.routeType != RouteTypePage || parsedPage.resolvedPageID != fileNode.ID || parsedPage.input.spaMode || !parsedPage.input.prettyURLs || parsedPage.input.indexID != nil {
		t.Fatalf("switch to page failed: %+v", parsedPage)
	}

	reqSwitchToNew := httptest.NewRequest(http.MethodPost, "/dashboard/website/1/edit", strings.NewReader("path=/moved&page_source=create_new&new_page_name=switched-page&is_active=on"))
	reqSwitchToNew.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_ = parseRequestForm(reqSwitchToNew)
	parsedNew := parseAndValidateRouteForm(context.Background(), app, reqSwitchToNew)
	if parsedNew.input.errMsg != "" || parsedNew.input.routeType != RouteTypePage || parsedNew.resolvedPageID <= 0 {
		t.Fatalf("switch to create_new failed: %+v", parsedNew)
	}
}

func TestParseDirParamPattern(t *testing.T) {
	pat, ok := parseDirParamPattern("blog/$slug.html", fsLib.NodeInfo{SlashPath: "/site/blog/$slug.html", Name: "$slug.html"})
	if !ok || pat.literalCount != 1 || len(pat.segments) != 2 || !pat.segments[1].isParam || pat.segments[1].paramName != "slug" || pat.segments[1].ext != ".html" {
		t.Fatalf("unexpected pattern: ok=%v pat=%+v", ok, pat)
	}
	if _, ok := parseDirParamPattern("blog/about.html", fsLib.NodeInfo{SlashPath: "/site/blog/about.html", Name: "about.html"}); ok {
		t.Fatal("static path should not parse as param pattern")
	}
}
