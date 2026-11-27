package lib

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func newAssetTestApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := webcomponents.RegisterRoutes(app); err != nil {
		t.Fatalf("webcomponents.RegisterRoutes: %v", err)
	}
	if err := RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	return app
}

func TestComponentRegistrationAndDocumentHeadInjection(t *testing.T) {
	app := newAssetTestApp(t)
	src, err := ComponentSource(app)
	if err != nil {
		t.Fatalf("ComponentSource: %v", err)
	}
	if strings.Contains(src, assetsPlaceholder) {
		t.Fatalf("placeholder %s was not replaced", assetsPlaceholder)
	}
	if err := webcomponents.Register(app, webcomponents.Component{Tag: Tag, Source: src}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	doc := webcomponents.Document(app, reg, templ.Raw(`<!DOCTYPE html><html><head><title>Builder</title></head><body><lariv-grapejs></lariv-grapejs></body></html>`))
	var buf bytes.Buffer
	if err := doc.Render(context.Background(), &buf); err != nil {
		t.Fatalf("Document.Render: %v", err)
	}
	html := buf.String()
	scriptPath, err := webcomponents.ScriptPath(app, reg[Tag])
	if err != nil {
		t.Fatalf("ScriptPath: %v", err)
	}
	want := `<script type="module" src="` + scriptPath + `"></script>`
	headEnd := strings.Index(html, "</head>")
	scriptPos := strings.Index(html, want)
	if headEnd < 0 || scriptPos < 0 || scriptPos > headEnd {
		t.Fatalf("expected %q inside <head>:\n%s", want, html)
	}
}

func TestAssetHandlerCacheSemantics(t *testing.T) {
	app := newAssetTestApp(t)
	idx, err := loadIndex()
	if err != nil {
		t.Fatalf("loadIndex: %v", err)
	}
	handler, err := AssetHandler()
	if err != nil {
		t.Fatalf("AssetHandler: %v", err)
	}
	mux := http.NewServeMux()
	pattern, err := httplib.Template(app, routeOwner, nameAsset)
	if err != nil {
		t.Fatalf("Template: %v", err)
	}
	mux.Handle("GET "+pattern, handler)

	for _, key := range []string{cssKey, jsKey} {
		a := idx[key]
		// 1. Valid version -> 200 immutable
		href, err := httplib.Path(app, routeOwner, nameAsset, key)
		if err != nil {
			t.Fatalf("Path(%s): %v", key, err)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, href+"?v="+a.version, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s valid ?v= got %d, want 200", key, rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != cacheImmutable {
			t.Fatalf("%s Cache-Control = %q, want %q", key, cc, cacheImmutable)
		}

		// 2. Missing ?v= -> 200 no-cache
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, href, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s missing ?v= got %d, want 200", key, rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != cacheNoCache {
			t.Fatalf("%s missing ?v= Cache-Control = %q, want %q", key, cc, cacheNoCache)
		}

		// 3. Wrong ?v= -> 404
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, href+"?v=stale", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s wrong ?v= got %d, want 404", key, rec.Code)
		}
	}
}
