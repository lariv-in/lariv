package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	grapejs "github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
)

func TestRouteCacheLookupUpsertDeleteAndNodeInvalidation(t *testing.T) {
	app, fs := newTestApp(t)
	cache := CacheFromApp(app)
	if cache == nil {
		t.Fatal("expected RouteCache on app bus")
	}

	headerNode := fs.putFile("/website/header.html", `<header>V1 Header</header>`)
	aboutNode := fs.putFile("/website/about.html", `{{ template "website/header.html" . }}<main>About V1 ({{ path }})</main>`)
	blogNode := fs.putFile("/website/blog.html", `<h1>Blog: {{ slug }}</h1>`)

	cache.SeedTestRoutes()
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:       10,
		Path:     "/about-us",
		PageID:   aboutNode.ID,
		IsActive: true,
	}, []int64{headerNode.ID})
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:       20,
		Path:     "/blog/*",
		PageID:   blogNode.ID,
		IsActive: true,
	}, nil)

	// Exact + ltree lookup
	cr, ok := cache.Match(context.Background(), "/about-us/")
	if !ok || cr.Route.ID != 10 {
		t.Fatalf("expected /about-us/ to match route 10, got ok=%v cr=%+v", ok, cr)
	}
	if _, ok := cache.Match(context.Background(), "/about_us"); !ok {
		t.Fatal("expected /about_us to match ltree key a_b -> about_us")
	}

	// Wildcard lookup
	blogCR, ok := cache.Match(context.Background(), "/blog/hello-world")
	if !ok || blogCR.Route.ID != 20 {
		t.Fatalf("expected wildcard match for /blog/hello-world, got ok=%v", ok)
	}

	// Render initial version
	mux := buildTestMux(t, app)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/about-us", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "V1 Header") || !strings.Contains(rec.Body.String(), "About V1") {
		t.Fatalf("unexpected initial render: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Update referenced header via filesystem replace_content -> triggers filesystem.on_change -> updates cache automatically
	if err := fsReplaceContent(context.Background(), app, headerNode.ID, strings.NewReader(`<header>V2 Header</header>`)); err != nil {
		t.Fatalf("fsReplaceContent header: %v", err)
	}

	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/about-us", nil))
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Body.String(), "V2 Header") {
		t.Fatalf("expected updated header after VNode mutation: code=%d body=%s", rec2.Code, rec2.Body.String())
	}

	// Update page content directly via filesystem replace_content
	if err := fsReplaceContent(context.Background(), app, aboutNode.ID, strings.NewReader(`{{ template "website/header.html" . }}<main>About V2</main>`)); err != nil {
		t.Fatalf("fsReplaceContent page: %v", err)
	}
	rec3 := httptest.NewRecorder()
	mux.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/about-us", nil))
	if rec3.Code != http.StatusOK || !strings.Contains(rec3.Body.String(), "About V2") || !strings.Contains(rec3.Body.String(), "V2 Header") {
		t.Fatalf("expected updated page+header after VNode mutation: code=%d body=%s", rec3.Code, rec3.Body.String())
	}

	// Update route path cleanly replaces old exact/ltree entries
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:       10,
		Path:     "/company",
		PageID:   aboutNode.ID,
		IsActive: true,
	}, []int64{headerNode.ID})
	if _, ok := cache.Match(context.Background(), "/about-us"); ok {
		t.Fatal("expected old path /about-us to be removed after route path update")
	}
	if _, ok := cache.Match(context.Background(), "/company"); !ok {
		t.Fatal("expected new path /company to be matched")
	}

	// Deactivation evicts route
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:       10,
		Path:     "/company",
		PageID:   aboutNode.ID,
		IsActive: false,
	}, nil)
	if _, ok := cache.Match(context.Background(), "/company"); ok {
		t.Fatal("expected deactivated route to be evicted from cache")
	}

	// Delete evicts wildcard route
	cache.DeleteRoute(20)
	if _, ok := cache.Match(context.Background(), "/blog/hello-world"); ok {
		t.Fatal("expected deleted wildcard route to be evicted")
	}
}

func TestRouteCacheCustomThemeInvalidation(t *testing.T) {
	app, fs := newTestApp(t)
	cache := CacheFromApp(app)
	cssNode := fs.putFile("/theme/custom.css", "body { color: crimson; }")
	pageNode := fs.putFile("/website/home.html", "<!DOCTYPE html><html><head></head><body><h1>Custom</h1></body></html>")

	cache.SeedTestRoutes()
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:       1,
		Path:     "/",
		PageID:   pageNode.ID,
		IsActive: true,
		Theme:    CustomThemeID,
	}, nil)

	// Populate customTheme snapshot slot directly to verify HandleNodeChange invalidates it
	cache.mu.Lock()
	cache.customTheme = customThemeCache{
		Loaded:    true,
		CSSNodeID: cssNode.ID,
		Theme:     &grapejs.Theme{Label: "Custom", CSS: "body { color: crimson; }"},
	}
	cache.mu.Unlock()

	theme, ok := cache.ResolveCustomTheme(context.Background())
	if !ok || !strings.Contains(theme.CSS, "crimson") {
		t.Fatalf("expected cached custom theme, got ok=%v theme=%+v", ok, theme)
	}

	// Emit change event for CSS VNode -> customTheme.Loaded becomes false
	cache.HandleNodeChange(context.Background(), fsLib.NodeChangeEvent{NodeID: cssNode.ID})
	cache.mu.RLock()
	stillLoaded := cache.customTheme.Loaded
	cache.mu.RUnlock()
	if stillLoaded {
		t.Fatal("expected custom theme cache to be invalidated on CSS VNode change")
	}
}

func TestRouteCacheIncludeAliasAndVFSFallback(t *testing.T) {
	app, fs := newTestApp(t)
	cache := CacheFromApp(app)
	mux := buildTestMux(t, app)

	// 1. Attached ref at /header.html resolves {{ template "website/header.html" . }}
	rootHeader := fs.putFile("/header.html", `<header>Root Header</header>`)
	page1 := fs.putFile("/pages/one.html", `{{ template "website/header.html" . }}<main>One</main>`)

	// 2. Attached ref at /lariv-website-html/footer.html resolves {{ template "website/footer.html" . }}
	prefixedFooter := fs.putFile("/lariv-website-html/footer.html", `<footer>Prefixed Footer</footer>`)
	page2 := fs.putFile("/lariv-website-html/pages/two.html", `{{ template "website/header.html" . }}<main>Two</main>{{ template "website/footer.html" . }}`)

	// 3. No attached refIDs -> VFS fallback finds /header.html relative to /pages/three.html and registers invalidation link
	page3 := fs.putFile("/pages/three.html", `{{ template "website/header.html" . }}<main>Three</main>`)

	cache.SeedTestRoutes()
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:       101,
		Path:     "/one",
		PageID:   page1.ID,
		IsActive: true,
	}, []int64{rootHeader.ID})
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:       102,
		Path:     "/two",
		PageID:   page2.ID,
		IsActive: true,
	}, []int64{rootHeader.ID, prefixedFooter.ID})
	cache.UpsertRoute(context.Background(), DBRoute{
		ID:       103,
		Path:     "/three",
		PageID:   page3.ID,
		IsActive: true,
	}, nil)

	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/one", []string{"<header>Root Header</header>", "<main>One</main>"}},
		{"/two", []string{"<header>Root Header</header>", "<main>Two</main>", "<footer>Prefixed Footer</footer>"}},
		{"/three", []string{"<header>Root Header</header>", "<main>Three</main>"}},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d body=%s", tc.path, rec.Code, rec.Body.String())
		}
		for _, w := range tc.want {
			if !strings.Contains(rec.Body.String(), w) {
				t.Fatalf("GET %s missing %q in %s", tc.path, w, rec.Body.String())
			}
		}
	}

	// Mutating /header.html via filesystem automatically invalidates /three even though it was resolved via VFS fallback
	if err := fsReplaceContent(context.Background(), app, rootHeader.ID, strings.NewReader(`<header>Updated Header</header>`)); err != nil {
		t.Fatalf("fsReplaceContent: %v", err)
	}
	rec3 := httptest.NewRecorder()
	mux.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/three", nil))
	if rec3.Code != http.StatusOK || !strings.Contains(rec3.Body.String(), "<header>Updated Header</header>") {
		t.Fatalf("expected VFS fallback route /three to reflect updated header, got code=%d body=%s", rec3.Code, rec3.Body.String())
	}
}

func TestBlogGoTemplatesRender(t *testing.T) {
	app, fs := newTestApp(t)
	cache := CacheFromApp(app)
	mux := buildTestMux(t, app)

	fs.putFile("/header.html", `<header>Nav</header>`)
	fs.putFile("/footer.html", `<footer>Foot</footer>`)

	blogsPage := fs.putFile("/pages/blogs.html", `<!DOCTYPE html><html><head><title>Blog</title></head><body>
{{ template "website/header.html" . }}
{{- $blogs := query "blogs" 20 0 }}
{{- if $blogs }}
	{{- range $blog := $blogs }}
	<article id="blog-card-{{ $blog.id }}">
		<h2>{{ $blog.title }}</h2>
		{{- if $blog.created_at }}<time datetime="{{ format_datetime $blog.created_at }}">{{ format_datetime $blog.created_at }}</time>{{- end }}
		{{- $tags := m2m_list "blogs" "p_blog_tags" "blog_tags" $blog.id }}
		{{- range $tag := $tags }}<span>#{{ $tag.name }}</span>{{- end }}
		{{- $author := m2o "blogs" "users" $blog.id }}
		<span>{{- if $author }}{{ $author.name }}{{- else }}Author ID: {{ $blog.created_by_id }}{{- end }}</span>
		<a href="/blogs/{{ or $blog.slug $blog.id }}">Read</a>
	</article>
	{{- end }}
{{- else }}
	<p>No Blog Posts Yet</p>
{{- end }}
{{ template "website/footer.html" . }}
</body></html>`)

	slugPage := fs.putFile("/pages/blogs_slug.html", `{{- $slug_value := slug -}}
{{- $blogs := query_where "blogs" "slug = ?" $slug_value -}}
{{- $blog := first $blogs -}}
<!DOCTYPE html><html><head>
<title>{{ if $blog }}{{ $blog.title }} — Lariv{{ else }}Lariv — Engineering Blog{{ end }}</title>
{{- if and $blog $blog.description }}<meta name="description" content="{{ $blog.description }}">{{- end }}
</head><body>
{{ template "website/header.html" . }}
{{- if $blog }}
	<h1>{{ $blog.title }}</h1>
	{{- if $blog.description }}<div class="lead">{{ markdown_unsafe $blog.description }}</div>{{- end }}
	<article>{{ markdown_unsafe $blog.content }}</article>
{{- else }}
	<h1>Article Not Found</h1>
{{- end }}
{{ template "website/footer.html" . }}
</body></html>`)

	// Populated mode
	RegisterTemplateFunc(app, "query", func(table string, args ...int) ([]map[string]any, error) {
		return []map[string]any{{
			"id":            int64(7),
			"title":         "Hello Go Templates",
			"slug":          "hello-go",
			"description":   "**Summary**",
			"content":       "# Heading\nBody text",
			"created_at":    time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC),
			"created_by_id": int64(1),
		}}, nil
	})
	RegisterTemplateFunc(app, "query_where", func(table, where string, bind ...any) ([]map[string]any, error) {
		if len(bind) > 0 && bind[0] == "hello-go" {
			return []map[string]any{{
				"id":          int64(7),
				"title":       "Hello Go Templates",
				"slug":        "hello-go",
				"description": "**Summary**",
				"content":     "# Heading\nBody text",
				"created_at":  time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC),
			}}, nil
		}
		return nil, nil
	})
	RegisterTemplateFunc(app, "m2m_list", func(left, m2m, right string, id any) ([]map[string]any, error) {
		return []map[string]any{{"name": "go"}}, nil
	})
	RegisterTemplateFunc(app, "m2o", func(left, right string, id any) (map[string]any, error) {
		return map[string]any{"name": "Ada"}, nil
	})

	cache.SeedTestRoutes()
	cache.UpsertRoute(context.Background(), DBRoute{ID: 201, Path: "/blogs", PageID: blogsPage.ID, IsActive: true}, nil)
	cache.UpsertRoute(context.Background(), DBRoute{ID: 202, Path: "/blogs/*", PageID: slugPage.ID, IsActive: true}, nil)

	recList := httptest.NewRecorder()
	mux.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/blogs", nil))
	if recList.Code != http.StatusOK || !strings.Contains(recList.Body.String(), "Hello Go Templates") || !strings.Contains(recList.Body.String(), `href="/blogs/hello-go"`) || !strings.Contains(recList.Body.String(), "#go") || !strings.Contains(recList.Body.String(), "Ada") {
		t.Fatalf("GET /blogs failed: code=%d body=%s", recList.Code, recList.Body.String())
	}

	recSlug := httptest.NewRecorder()
	mux.ServeHTTP(recSlug, httptest.NewRequest(http.MethodGet, "/blogs/hello-go", nil))
	if recSlug.Code != http.StatusOK || !strings.Contains(recSlug.Body.String(), "<strong>Summary</strong>") || !strings.Contains(recSlug.Body.String(), "<h1") {
		t.Fatalf("GET /blogs/hello-go failed: code=%d body=%s", recSlug.Code, recSlug.Body.String())
	}

	recMissing := httptest.NewRecorder()
	mux.ServeHTTP(recMissing, httptest.NewRequest(http.MethodGet, "/blogs/does-not-exist", nil))
	if recMissing.Code != http.StatusOK || !strings.Contains(recMissing.Body.String(), "Article Not Found") {
		t.Fatalf("GET /blogs/does-not-exist failed: code=%d body=%s", recMissing.Code, recMissing.Body.String())
	}

	// Empty blog list
	RegisterTemplateFunc(app, "query", func(table string, args ...int) ([]map[string]any, error) {
		return nil, nil
	})
	recEmpty := httptest.NewRecorder()
	mux.ServeHTTP(recEmpty, httptest.NewRequest(http.MethodGet, "/blogs", nil))
	if recEmpty.Code != http.StatusOK || !strings.Contains(recEmpty.Body.String(), "No Blog Posts Yet") {
		t.Fatalf("GET /blogs (empty) failed: code=%d body=%s", recEmpty.Code, recEmpty.Body.String())
	}
}

func TestDeploymentLarivWebsiteHTMLPagesRender(t *testing.T) {
	deployRoot := filepath.Join("..", "..", "..", "..", "deployments", "lariv-website-html")
	pagesDir := filepath.Join(deployRoot, "pages")
	entries, err := os.ReadDir(pagesDir)
	if err != nil {
		t.Skipf("deployment directory %s not present: %v", pagesDir, err)
	}

	app, fs := newTestApp(t)
	cache := CacheFromApp(app)
	mux := buildTestMux(t, app)

	headerBytes, err := os.ReadFile(filepath.Join(deployRoot, "header.html"))
	if err != nil {
		t.Fatalf("read header.html: %v", err)
	}
	footerBytes, err := os.ReadFile(filepath.Join(deployRoot, "footer.html"))
	if err != nil {
		t.Fatalf("read footer.html: %v", err)
	}
	headerNode := fs.putFile("/header.html", string(headerBytes))
	footerNode := fs.putFile("/footer.html", string(footerBytes))

	RegisterTemplateFunc(app, "query", func(table string, args ...int) ([]map[string]any, error) {
		return []map[string]any{{
			"id":            int64(1),
			"title":         "Sample Post",
			"slug":          "sample-post",
			"description":   "Sample description",
			"content":       "# Sample Content",
			"created_at":    time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC),
			"created_by_id": int64(1),
		}}, nil
	})
	RegisterTemplateFunc(app, "query_where", func(table, where string, bind ...any) ([]map[string]any, error) {
		return []map[string]any{{
			"id":            int64(1),
			"title":         "Sample Post",
			"slug":          "sample-post",
			"description":   "Sample description",
			"content":       "# Sample Content",
			"created_at":    time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC),
			"created_by_id": int64(1),
		}}, nil
	})
	RegisterTemplateFunc(app, "m2m_list", func(left, m2m, right string, id any) ([]map[string]any, error) {
		return []map[string]any{{"name": "architecture"}}, nil
	})
	RegisterTemplateFunc(app, "m2o", func(left, right string, id any) (map[string]any, error) {
		return map[string]any{"name": "Lariv Team", "email": "support@lariv.in"}, nil
	})

	cache.SeedTestRoutes()
	var routeID int64 = 1
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".html" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(pagesDir, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		node := fs.putFile("/pages/"+entry.Name(), string(raw))
		routePath := "/" + strings.TrimSuffix(entry.Name(), ".html")
		if entry.Name() == "index.html" {
			routePath = "/"
		}
		cache.UpsertRoute(context.Background(), DBRoute{
			ID:       routeID,
			Path:     routePath,
			PageID:   node.ID,
			IsActive: true,
		}, []int64{headerNode.ID, footerNode.ID})
		routeID++

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, routePath, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("render %s (%s): code=%d body=%s", entry.Name(), routePath, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "<nav") || !strings.Contains(rec.Body.String(), "<footer") {
			t.Fatalf("render %s (%s): missing header/footer in output", entry.Name(), routePath)
		}
	}
}
