package lib

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serveCalendarJS(t *testing.T, target string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("GET /web-components/calendarjs/{name}", CalendarJSHandler())
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestCalendarJSServesStylesheet(t *testing.T) {
	rec := serveCalendarJS(t, "/web-components/calendarjs/style.css?v="+CalendarJSVersion(), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/css") {
		t.Fatalf("content type %q", got)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "br" {
		t.Fatalf("content encoding %q, want br", got)
	}
	if rec.Body.Len() < 1000 {
		t.Fatalf("body is %d bytes", rec.Body.Len())
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheControlImmutable {
		t.Fatalf("versioned cache-control %q", got)
	}
}

func TestCalendarJSRevalidatesAndRejectsUnknown(t *testing.T) {
	rec := serveCalendarJS(t, "/web-components/calendarjs/style.css?v=other", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != cacheControlNoCache {
		t.Fatalf("status %d cache-control %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	etag := rec.Header().Get("ETag")
	again := serveCalendarJS(t, "/web-components/calendarjs/style.css", http.Header{"If-None-Match": {etag}})
	if again.Code != http.StatusNotModified {
		t.Fatalf("conditional request status %d", again.Code)
	}
	if bad := serveCalendarJS(t, "/web-components/calendarjs/missing.css", nil); bad.Code != http.StatusNotFound {
		t.Fatalf("missing.css status %d", bad.Code)
	}
}

func TestRoutesScriptAdvertisesCalendarJS(t *testing.T) {
	out, err := routesScript(routedApp(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"calendarjs":"/web-components/calendarjs/{name}"`, `"calendarjsVersion":"` + CalendarJSVersion() + `"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("routes block missing %s: %s", want, out)
		}
	}
}
