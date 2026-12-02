package lib

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// assetRoutesApp is an app whose routes map holds the asset route, as the register phase leaves it.
func assetRoutesApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	if err := RegisterRoutes(app); err != nil {
		t.Fatalf("RegisterRoutes: %v", err)
	}
	return app
}

func TestComponentSourceFillsAssetURLs(t *testing.T) {
	t.Parallel()
	src, err := ComponentSource(assetRoutesApp(t))
	if err != nil {
		t.Fatalf("ComponentSource: %v", err)
	}
	if strings.Contains(src, "__LARIV_TYPST_ASSETS__") {
		t.Fatal("placeholder was not replaced")
	}
	for _, want := range []string{
		`/typst/typst_ts_web_compiler_bg.wasm?v=`,
		`/typst/typst_ts_renderer_bg.wasm?v=`,
		`/typst/fonts/LibertinusSerif-Regular.otf?v=`,
		`/typst/fonts/LiberationSans-Regular.ttf?v=`,
		`customElements.define("lariv-typst"`,
		`"preview"`,
		`createElement("iframe")`,
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("component source missing %q", want)
		}
	}
}

func TestWasmServedBrotliEncoded(t *testing.T) {
	t.Parallel()
	handler, err := AssetHandler()
	if err != nil {
		t.Fatalf("AssetHandler: %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /typst/{file...}", handler)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/typst/typst_ts_web_compiler_bg.wasm", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "br" {
		t.Fatalf("Content-Encoding = %q, want br", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/wasm" {
		t.Fatalf("Content-Type = %q, want application/wasm", got)
	}
}

func TestAssetHandler(t *testing.T) {
	t.Parallel()
	handler, err := AssetHandler()
	if err != nil {
		t.Fatalf("AssetHandler: %v", err)
	}
	idx, err := loadIndex()
	if err != nil {
		t.Fatalf("loadIndex: %v", err)
	}
	compilerVersion := idx[compilerKey].version

	mux := http.NewServeMux()
	mux.Handle("GET /typst/{file...}", handler)

	cases := []struct {
		name        string
		target      string
		ifNoneMatch string
		wantStatus  int
		wantType    string
	}{
		{"compiler with matching version", "/typst/typst_ts_web_compiler_bg.wasm?v=" + compilerVersion, "", http.StatusOK, "application/wasm"},
		{"compiler without version", "/typst/typst_ts_web_compiler_bg.wasm", "", http.StatusOK, "application/wasm"},
		{"compiler stale version", "/typst/typst_ts_web_compiler_bg.wasm?v=deadbeef", "", http.StatusNotFound, ""},
		{"compiler revalidated", "/typst/typst_ts_web_compiler_bg.wasm?v=" + compilerVersion, `"` + compilerVersion + `"`, http.StatusNotModified, ""},
		{"font", "/typst/fonts/LibertinusSerif-Regular.otf", "", http.StatusOK, "font/otf"},
		{"unknown file", "/typst/missing.wasm", "", http.StatusNotFound, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			if tc.ifNoneMatch != "" {
				req.Header.Set("If-None-Match", tc.ifNoneMatch)
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if tc.wantType != "" && rec.Header().Get("Content-Type") != tc.wantType {
				t.Fatalf("Content-Type = %q, want %q", rec.Header().Get("Content-Type"), tc.wantType)
			}
		})
	}
}
