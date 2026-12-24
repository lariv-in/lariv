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
	if strings.Contains(src, "__LARIV_MILKDOWN_ASSETS__") {
		t.Fatal("placeholder was not replaced")
	}
	for _, want := range []string{
		`/milkdown/css/prosemirror.css?v=`,
		`/milkdown/css/tables.css?v=`,
		`/milkdown/css/theme-nord.css?v=`,
		`customElements.define("lariv-milkdown"`,
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("component source missing %q", want)
		}
	}

	crepeSrc, err := CrepeComponentSource(assetRoutesApp(t))
	if err != nil {
		t.Fatalf("CrepeComponentSource: %v", err)
	}
	if strings.Contains(crepeSrc, "__LARIV_MILKDOWN_ASSETS__") {
		t.Fatal("crepe placeholder was not replaced")
	}
	for _, want := range []string{
		`/milkdown/css/crepe.css?v=`,
		`customElements.define("lariv-milkdown-crepe"`,
		`SetTextAlign`,
		`Align center`,
		`WYSIWYG`,
		`Markdown`,
		`slot[name="tab"]`,
		`lariv-milkdown-tab-change`,
		`addTab`,
		`no-tabs`,
	} {
		if !strings.Contains(crepeSrc, want) {
			t.Fatalf("crepe component source missing %q", want)
		}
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
	themeVersion := idx["css/theme-nord.css"].version

	mux := http.NewServeMux()
	mux.Handle("GET /milkdown/{file...}", handler)

	cases := []struct {
		name        string
		target      string
		ifNoneMatch string
		wantStatus  int
		wantType    string
		wantCache   string
	}{
		{"matching version", "/milkdown/css/theme-nord.css?v=" + themeVersion, "", http.StatusOK, "text/css; charset=utf-8", cacheImmutable},
		{"without version", "/milkdown/css/theme-nord.css", "", http.StatusOK, "text/css; charset=utf-8", cacheNoCache},
		{"stale version", "/milkdown/css/theme-nord.css?v=deadbeef", "", http.StatusNotFound, "", ""},
		{"revalidated", "/milkdown/css/theme-nord.css?v=" + themeVersion, `"` + themeVersion + `"`, http.StatusNotModified, "", ""},
		{"prosemirror css", "/milkdown/css/prosemirror.css", "", http.StatusOK, "text/css; charset=utf-8", cacheNoCache},
		{"tables css", "/milkdown/css/tables.css", "", http.StatusOK, "text/css; charset=utf-8", cacheNoCache},
		{"crepe css", "/milkdown/css/crepe.css", "", http.StatusOK, "text/css; charset=utf-8", cacheNoCache},
		{"missing file", "/milkdown/css/nope.css", "", http.StatusNotFound, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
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
			if tc.wantStatus == http.StatusOK && rec.Header().Get("Content-Encoding") != "br" {
				t.Fatalf("Content-Encoding = %q, want br", rec.Header().Get("Content-Encoding"))
			}
			if tc.wantCache != "" && rec.Header().Get("Cache-Control") != tc.wantCache {
				t.Fatalf("Cache-Control = %q, want %q", rec.Header().Get("Cache-Control"), tc.wantCache)
			}
		})
	}
}
