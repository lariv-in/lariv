package lib

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestBaseServiceWorkerRegisteredByInstall(t *testing.T) {
	t.Parallel()
	app, mux := newTestApp(t, nil)

	src, ok := LookupServiceWorker(app, "/sw/pwa.js")
	if !ok {
		t.Fatal("default /sw/pwa.js not registered")
	}
	for _, want := range []string{"/offline", "lariv-pwa-v1", "larivPwaCacheName", "larivOfflineUrl", "self.registration.scope", "/web-components/"} {
		if !strings.Contains(src, want) {
			t.Fatalf("default_sw.js missing %q", want)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/serviceworker.js", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/javascript") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if got := rec.Body.String(); got != "import \"/sw/pwa.js\";\n" {
		t.Fatalf("/serviceworker.js = %q", got)
	}

	reqMod := httptest.NewRequest(http.MethodGet, "/sw/pwa.js", nil)
	recMod := httptest.NewRecorder()
	mux.ServeHTTP(recMod, reqMod)
	if recMod.Code != http.StatusOK || !strings.Contains(recMod.Body.String(), "larivPwaCacheName") {
		t.Fatalf("/sw/pwa.js status=%d body=%q", recMod.Code, recMod.Body.String())
	}
}

func TestServiceWorkerDuplicateOrderAndValidation(t *testing.T) {
	t.Parallel()
	app, mux := newTestApp(t, nil)

	// Duplicate path keeps first registration.
	if err := RegisterServiceWorker(app, ServiceWorkerModule{Path: "/sw/pwa.js", Source: "override", Order: 99}); err != nil {
		t.Fatalf("duplicate RegisterServiceWorker: %v", err)
	}
	if src, _ := LookupServiceWorker(app, "/sw/pwa.js"); src == "override" {
		t.Fatal("duplicate registration should keep the first")
	}

	// Extra modules sort by (Order, Path).
	if err := RegisterServiceWorker(app, ServiceWorkerModule{Path: "/sw/z.js", Source: "z", Order: 10}); err != nil {
		t.Fatalf("register z: %v", err)
	}
	if err := RegisterServiceWorker(app, ServiceWorkerModule{Path: "/sw/a.js", Source: "a", Order: 10}); err != nil {
		t.Fatalf("register a: %v", err)
	}
	wantEntry := "import \"/sw/pwa.js\";\nimport \"/sw/a.js\";\nimport \"/sw/z.js\";\n"
	if got := EntryScript(app); got != wantEntry {
		t.Fatalf("EntryScript = %q, want %q", got, wantEntry)
	}

	// Invalid paths are rejected.
	for _, bad := range []string{"/other/extra.js", "/sw/.js", "/sw/../evil.js", "/sw/foo.js?x=1"} {
		if err := RegisterServiceWorker(app, ServiceWorkerModule{Path: bad, Source: "nope"}); err == nil {
			t.Fatalf("expected error for invalid SW path %q", bad)
		}
	}

	// Unregistered /sw/* module returns 404.
	req := httptest.NewRequest(http.MethodGet, "/sw/missing.js", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/sw/missing.js status = %d, want 404", rec.Code)
	}
}

func TestRelocatedOfflineRouteUpdatesDefaultSW(t *testing.T) {
	t.Parallel()
	app, _ := newTestApp(t, nil)
	if err := httplib.RelocateOwner(app, routeOwner, "/app"); err != nil {
		t.Fatalf("RelocateOwner: %v", err)
	}
	src, ok := LookupServiceWorker(app, "/sw/pwa.js")
	if !ok {
		t.Fatal("missing /sw/pwa.js")
	}
	if !strings.Contains(src, `const OFFLINE_BASE = "/app/offline";`) {
		t.Fatalf("expected relocated offline base in SW, got %s", src)
	}
}
