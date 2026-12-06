package lib

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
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

func TestRunTypstFontsPhaseLoadsLocalAndHTTPFonts(t *testing.T) {
	t.Parallel()

	localDir := t.TempDir()
	localPath := filepath.Join(localDir, "Poppins-Regular.ttf")
	localBytes := []byte("fake-poppins-ttf")
	if err := os.WriteFile(localPath, localBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	httpBytes := []byte("fake-noto-ttf")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/NotoSans-Regular.ttf" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(httpBytes)
	}))
	defer srv.Close()

	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	app.SetItem(&routes, "routes")
	app.SetItem(&map[string]webcomponents.Component{}, "web_components")
	if err := (RegisterTypstRoutePhase{}).Begin(app); err != nil {
		t.Fatalf("RegisterTypstRoutePhase: %v", err)
	}
	if err := (RegisterTypstComponentPhase{}).Begin(app); err != nil {
		t.Fatalf("RegisterTypstComponentPhase: %v", err)
	}

	cfg, ok := app.GetItem[*Config]("config", configNamespace)
	if !ok || cfg == nil {
		t.Fatal("expected *Config registered on app bus")
	}
	cfg.Fonts = []string{localPath, srv.URL + "/NotoSans-Regular.ttf"}

	if err := httplib.RunServeStartup(app); err != nil {
		t.Fatalf("RunServeStartup: %v", err)
	}

	reg, err := webcomponents.FromApp(app)
	if err != nil {
		t.Fatal(err)
	}
	src := reg[Tag].Source
	for _, want := range []string{`/typst/fonts/Poppins-Regular.ttf?v=`, `/typst/fonts/NotoSans-Regular.ttf?v=`} {
		if !strings.Contains(src, want) {
			t.Fatalf("component source missing %q", want)
		}
	}

	handler, err := AssetHandlerFor(app)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /typst/{file...}", handler)

	for _, tc := range []struct {
		path string
		want []byte
	}{
		{"/typst/fonts/Poppins-Regular.ttf", localBytes},
		{"/typst/fonts/NotoSans-Regular.ttf", httpBytes},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK || rec.Body.String() != string(tc.want) {
			t.Fatalf("GET %s = (%d, %q), want (200, %q)", tc.path, rec.Code, rec.Body.String(), tc.want)
		}
		if got := rec.Header().Get("Content-Type"); got != "font/ttf" {
			t.Fatalf("GET %s Content-Type = %q, want font/ttf", tc.path, got)
		}
	}
}

func TestGoogleFontsGitLoader(t *testing.T) {
	t.Parallel()

	const metadataPB = `
name: "Space Mono"
designer: "Colophon Foundry"
license: "OFL"
fonts {
  name: "Space Mono"
  style: "normal"
  weight: 400
  filename: "SpaceMono-Regular.ttf"
}
fonts {
  name: "Space Mono"
  style: "italic"
  weight: 400
  filename: "SpaceMono-Italic.ttf"
}
`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ofl/spacemono/METADATA.pb":
			_, _ = w.Write([]byte(metadataPB))
		case "/ofl/spacemono/SpaceMono-Regular.ttf":
			_, _ = w.Write([]byte("space-mono-regular"))
		case "/ofl/spacemono/SpaceMono-Italic.ttf":
			_, _ = w.Write([]byte("space-mono-italic"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	idx, err := loadConfiguredFonts(context.Background(), []string{"googlefontsgit://ofl/spacemono"}, srv.URL)
	if err != nil {
		t.Fatalf("loadConfiguredFonts: %v", err)
	}
	for name, want := range map[string]string{
		"fonts/SpaceMono-Regular.ttf": "space-mono-regular",
		"fonts/SpaceMono-Italic.ttf":  "space-mono-italic",
	} {
		a, ok := idx[name]
		if !ok {
			t.Fatalf("missing %q in assetIndex", name)
		}
		if string(a.data) != want || a.contentType != "font/ttf" {
			t.Fatalf("%q = (%q, %q), want (%q, font/ttf)", name, string(a.data), a.contentType, want)
		}
	}

	if _, err := loadConfiguredFonts(context.Background(), []string{"googlefontsgit://ofl"}, srv.URL); err == nil {
		t.Fatal("expected error for invalid googlefontsgit path")
	}
}
