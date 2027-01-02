package lib

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestKatexHandlerServesAssets(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.Handle("GET /web-components/katex/{name...}", KatexHandler())

	version := KatexVersion()
	if version == "" {
		t.Fatal("expected non-empty KatexVersion")
	}

	req := httptest.NewRequest(http.MethodGet, "/web-components/katex/katex.min.js?v="+version, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("katex.min.js status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Fatalf("katex.min.js Content-Type = %q", ct)
	}
	if ce := rec.Header().Get("Content-Encoding"); ce != "br" {
		t.Fatalf("katex.min.js Content-Encoding = %q, want br", ce)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != cacheControlImmutable {
		t.Fatalf("katex.min.js Cache-Control = %q, want %q", cc, cacheControlImmutable)
	}

	etag := rec.Header().Get("ETag")
	req = httptest.NewRequest(http.MethodGet, "/web-components/katex/katex.min.js?v="+version, nil)
	req.Header.Set("If-None-Match", etag)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("ETag revalidation status = %d, want 304", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/web-components/katex/katex.css?v="+version, nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("katex.css status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Fatalf("katex.css Content-Type = %q", ct)
	}

	req = httptest.NewRequest(http.MethodGet, "/web-components/katex/fonts/KaTeX_Main-Regular.woff2", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("font status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "font/woff2" {
		t.Fatalf("font Content-Type = %q, want font/woff2", ct)
	}
	if ce := rec.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("font Content-Encoding = %q, want empty", ce)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != cacheControlNoCache {
		t.Fatalf("font Cache-Control = %q, want %q", cc, cacheControlNoCache)
	}

	req = httptest.NewRequest(http.MethodGet, "/web-components/katex/LICENSE", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("LICENSE status = %d, want 404", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/web-components/katex/traversal", nil)
	req.SetPathValue("name", "../maplibre/maplibre-gl.css")
	rec = httptest.NewRecorder()
	KatexHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("traversal status = %d, want 404", rec.Code)
	}
}

func TestSlotIncludesKatexRoute(t *testing.T) {
	t.Parallel()
	app := routedApp(t)
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	routes, err := routesScript(app)
	if err != nil {
		t.Fatalf("routesScript: %v", err)
	}
	if !strings.Contains(routes, `"katex":"/web-components/katex/{name...}"`) {
		t.Fatalf("routesScript missing katex template: %s", routes)
	}
	if !strings.Contains(routes, `"katexVersion":"`+KatexVersion()+`"`) {
		t.Fatalf("routesScript missing katexVersion: %s", routes)
	}
}
