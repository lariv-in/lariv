package lib

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIconSVG(t *testing.T) {
	t.Parallel()
	body, etag, ok := IconSVG("menu-2")
	if !ok {
		t.Fatal("menu-2 was not found")
	}
	if !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) {
		t.Fatalf("etag = %q", etag)
	}
	for _, want := range []string{"<svg", "M4 6l16 0", "M4 12l16 0", "M4 18l16 0", `stroke="currentColor"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("menu-2 svg missing %q\n%s", want, body)
		}
	}
	again, _, ok := IconSVG("menu-2")
	if !ok || again != body {
		t.Fatal("cached icon did not match")
	}
}

func TestIconSVGRejectsUnknownNames(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"", "Menu2", "../menu-2", "menu-2.html", "no/such", "no-such-icon"} {
		if _, _, ok := IconSVG(name); ok {
			t.Fatalf("accepted %q", name)
		}
	}
}

func TestIconHandler(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.Handle("GET /web-components/icons/{name}", IconHandler())

	req := httptest.NewRequest(http.MethodGet, "/web-components/icons/menu-2", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/svg+xml; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	etag := rec.Header().Get("ETag")
	body, _ := io.ReadAll(rec.Body)
	if !strings.Contains(string(body), "M4 12l16 0") {
		t.Fatalf("body = %q", body)
	}

	cached := httptest.NewRequest(http.MethodGet, "/web-components/icons/menu-2", nil)
	cached.Header.Set("If-None-Match", etag)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, cached)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("revalidated status = %d", rec.Code)
	}

	missing := httptest.NewRequest(http.MethodGet, "/web-components/icons/no-such-icon", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, missing)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d", rec.Code)
	}
}
