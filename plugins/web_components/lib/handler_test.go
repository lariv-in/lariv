package lib

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesCachedScript(t *testing.T) {
	t.Parallel()
	c := Component{Tag: "user-card", Source: "export {}", Version: "deadbeef"}
	reg := Registry{"user-card": c}
	mux := http.NewServeMux()
	mux.Handle("GET /web-components/{name}", Handler(reg))

	req := httptest.NewRequest(http.MethodGet, ScriptPath(c), nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheControlImmutable {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := rec.Header().Get("ETag"); got != `"deadbeef"` {
		t.Fatalf("ETag = %q", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/javascript; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	body, _ := io.ReadAll(rec.Body)
	if string(body) != "export {}" {
		t.Fatalf("body = %q", body)
	}
}

func TestHandlerNotModified(t *testing.T) {
	t.Parallel()
	c := Component{Tag: "user-card", Source: "export {}", Version: "deadbeef"}
	reg := Registry{"user-card": c}
	mux := http.NewServeMux()
	mux.Handle("GET /web-components/{name}", Handler(reg))

	req := httptest.NewRequest(http.MethodGet, ScriptPath(c), nil)
	req.Header.Set("If-None-Match", `"deadbeef"`)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want 304", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	if len(body) != 0 {
		t.Fatalf("body = %q, want empty", body)
	}
}

func TestHandlerNotFoundWrongVersion(t *testing.T) {
	t.Parallel()
	c := Component{Tag: "user-card", Source: "export {}", Version: "deadbeef"}
	reg := Registry{"user-card": c}
	mux := http.NewServeMux()
	mux.Handle("GET /web-components/{name}", Handler(reg))

	req := httptest.NewRequest(http.MethodGet, "/web-components/user-card.js?v=wrong", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("wrong v: status = %d", rec.Code)
	}
}

func TestHandlerServesWithoutVersionQuery(t *testing.T) {
	t.Parallel()
	c := Component{Tag: "lariv-runtime", Source: "export function fetchFragment() {}", Version: "abc123"}
	reg := Registry{"lariv-runtime": c}
	mux := http.NewServeMux()
	mux.Handle("GET /web-components/{name}", Handler(reg))

	req := httptest.NewRequest(http.MethodGet, "/web-components/lariv-runtime.js", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheControlNoCache {
		t.Fatalf("Cache-Control = %q, want %q", got, cacheControlNoCache)
	}
	body, _ := io.ReadAll(rec.Body)
	if !strings.Contains(string(body), "fetchFragment") {
		t.Fatalf("body = %q", body)
	}
}
