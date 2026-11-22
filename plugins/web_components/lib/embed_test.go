package lib

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegisterEmbedded(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	if _, ok := reg["lariv-runtime"]; !ok {
		t.Fatal("expected lariv-runtime")
	}
	if _, ok := reg["lariv-input-text"]; !ok {
		t.Fatal("expected lariv-input-text")
	}
	if _, ok := reg["lariv-form"]; !ok {
		t.Fatal("expected lariv-form")
	}
	if len(reg) < 50 {
		t.Fatalf("registered %d components, want at least 50", len(reg))
	}
}

func TestEmbeddedRuntimeAndInputTextServed(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}
	reg, err := FromApp(app)
	if err != nil {
		t.Fatalf("FromApp: %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /web-components/{name}", Handler(reg))

	req := httptest.NewRequest(http.MethodGet, "/web-components/lariv-runtime.js", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("runtime status = %d", rec.Code)
	}
	runtimeBody, _ := io.ReadAll(rec.Body)
	if !strings.Contains(string(runtimeBody), "export async function fetchFragment") {
		t.Fatalf("runtime missing fetchFragment: %s", runtimeBody)
	}

	input := reg["lariv-input-text"]
	req = httptest.NewRequest(http.MethodGet, ScriptPath(input), nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("input-text status = %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheControlImmutable {
		t.Fatalf("Cache-Control = %q", got)
	}
	body, _ := io.ReadAll(rec.Body)
	src := string(body)
	if !strings.Contains(src, `customElements.define("lariv-input-text"`) {
		t.Fatalf("missing define: %s", src)
	}
	if !strings.Contains(src, "<style>") {
		t.Fatal("missing style")
	}
	if !strings.Contains(src, `part="control"`) {
		t.Fatal(`missing part="control"`)
	}

	form := reg["lariv-form"]
	if !strings.Contains(form.Source, `from "./lariv-runtime.js"`) {
		t.Fatalf("form should import runtime: %s", form.Source)
	}
}
