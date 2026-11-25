package lib

import (
	"crypto/sha256"
	"encoding/hex"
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

	req := httptest.NewRequest(http.MethodGet, mustScriptPath(t, routedApp(t), c), nil)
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

	req := httptest.NewRequest(http.MethodGet, mustScriptPath(t, routedApp(t), c), nil)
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

func TestHandlerPinsRelativeImports(t *testing.T) {
	t.Parallel()
	text := Component{Tag: "lariv-input-text", Source: "export class LarivInputText {}", Version: "text-hash"}
	email := Component{
		Tag:     "lariv-input-email",
		Source:  "import { LarivInputText } from \"./lariv-input-text.js\";\nexport class LarivInputEmail {}",
		Version: "email-hash",
	}
	reg := Registry{text.Tag: text, email.Tag: email}
	mux := http.NewServeMux()
	mux.Handle("GET /web-components/{name}", Handler(reg))

	req := httptest.NewRequest(http.MethodGet, mustScriptPath(t, routedApp(t), email), nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	body, _ := io.ReadAll(rec.Body)
	want := `from "./lariv-input-text.js?v=text-hash"`
	if !strings.Contains(string(body), want) {
		t.Fatalf("body = %q, want %q", body, want)
	}
}

func TestPinVersionsFollowsImports(t *testing.T) {
	t.Parallel()
	icon := Component{Tag: "lariv-icon", Source: "export const icon = 1\n"}
	button := Component{Tag: "lariv-button-submit", Source: "import \"./lariv-icon.js\";\nexport class B {}\n"}
	reg := Registry{icon.Tag: icon, button.Tag: button}
	sum := sha256.Sum256([]byte(icon.Source))
	icon.Version = hex.EncodeToString(sum[:])
	reg[icon.Tag] = icon

	pinVersions(reg)
	first := reg[button.Tag].Version
	body := rewriteImports(button.Source, reg)
	if !strings.Contains(body, "?v="+reg[icon.Tag].Version) {
		t.Fatalf("body = %q", body)
	}
	sum = sha256.Sum256([]byte(body))
	if first != hex.EncodeToString(sum[:]) {
		t.Fatalf("version = %s, want hash of served body", first)
	}

	icon.Source = "export const icon = 2\n"
	sum = sha256.Sum256([]byte(icon.Source))
	icon.Version = hex.EncodeToString(sum[:])
	reg[icon.Tag] = icon
	pinVersions(reg)
	if reg[button.Tag].Version == first {
		t.Fatal("importer version did not change with the icon")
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
