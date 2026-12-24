package lib

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serveMaplibre(t *testing.T, target string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("GET /web-components/maplibre/{name}", MaplibreHandler())
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestMaplibreServesEveryAssetBesideTheModule(t *testing.T) {
	cases := map[string]string{
		"maplibre-gl.mjs":        "text/javascript",
		"maplibre-gl-worker.mjs": "text/javascript",
		"maplibre-gl.css":        "text/css",
	}
	for name, contentType := range cases {
		rec := serveMaplibre(t, "/web-components/maplibre/"+name+"?v="+MaplibreVersion(), nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", name, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, contentType) {
			t.Fatalf("%s: content type %q", name, got)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "br" {
			t.Fatalf("%s: content encoding %q, want br", name, got)
		}
		if rec.Body.Len() < 1000 {
			t.Fatalf("%s: body is %d bytes", name, rec.Body.Len())
		}
		if got := rec.Header().Get("Cache-Control"); got != cacheControlImmutable {
			t.Fatalf("%s: versioned request cache-control %q", name, got)
		}
	}
}

func TestMaplibreRevalidatesUnversionedRequests(t *testing.T) {
	// MapLibre requests its worker with a version string of its own.
	rec := serveMaplibre(t, "/web-components/maplibre/maplibre-gl-worker.mjs?v=other", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != cacheControlNoCache {
		t.Fatalf("status %d cache-control %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	etag := rec.Header().Get("ETag")
	again := serveMaplibre(t, "/web-components/maplibre/maplibre-gl-worker.mjs", http.Header{"If-None-Match": {etag}})
	if again.Code != http.StatusNotModified {
		t.Fatalf("conditional request status %d", again.Code)
	}
}

func TestMaplibreRejectsUnknownFiles(t *testing.T) {
	for _, name := range []string{"missing.js", "..%2Fgo.mod", "maplibre-gl.mjs.map"} {
		if rec := serveMaplibre(t, "/web-components/maplibre/"+name, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("%s: status %d", name, rec.Code)
		}
	}
}

func TestRoutesScriptAdvertisesMaplibre(t *testing.T) {
	out, err := routesScript(routedApp(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"maplibre":"/web-components/maplibre/{name}"`, `"maplibreVersion":"` + MaplibreVersion() + `"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("routes block missing %s: %s", want, out)
		}
	}
}
