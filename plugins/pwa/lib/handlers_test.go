package lib

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestManifestHandlerAndRelatedApps(t *testing.T) {
	t.Parallel()
	cfg := &PwaConfigSet{
		PwaConfig: PwaConfig{
			AppName:            "Lariv",
			AppStartURL:        "/dashboard/",
			AppDisplay:         "standalone",
			AppDisplayOverride: []string{"window-controls-overlay", "standalone"},
			AppPackageName:     "com.example.lariv",
			AppIcons: []PwaIconConfig{
				{Src: "/static/pwa/icon-192.png", Sizes: "192x192"},
			},
			AppScreenshots: []PwaScreenshotConfig{
				{Src: "/static/pwa/wide.png", Purpose: "maskable", FormFactor: "wide"},
			},
		},
		Apps: []PwaConfig{
			{
				AppName:     "Kiosk",
				AppScope:    "/kiosk/",
				AppStartURL: "/kiosk/",
				StaticDir:   "kiosk-pwa",
				AppIcons: []PwaIconConfig{
					{Src: "/static/pwa/icon-192.png", Sizes: "192x192"},
				},
			},
		},
	}
	_, mux := newTestApp(t, cfg)

	// Root manifest
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/app.webmanifest", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("manifest status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/manifest+json") {
		t.Fatalf("Content-Type = %q", ct)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if body["id"] != "/dashboard/" || body["name"] != "Lariv" || body["short_name"] != "Lariv" {
		t.Fatalf("unexpected manifest identity: %+v", body)
	}
	icons := body["icons"].([]any)
	if icons[0].(map[string]any)["purpose"] != "any" {
		t.Fatalf("expected default purpose 'any', got %+v", icons[0])
	}
	shots := body["screenshots"].([]any)
	if shots[0].(map[string]any)["form_factor"] != "wide" {
		t.Fatalf("unexpected screenshot: %+v", shots[0])
	}
	related := body["related_applications"].([]any)
	if len(related) != 2 {
		t.Fatalf("related_applications len = %d, want 2", len(related))
	}
	if related[0].(map[string]any)["url"] != "/app.webmanifest" || related[1].(map[string]any)["platform"] != "play" {
		t.Fatalf("unexpected related_applications: %+v", related)
	}

	// Scoped manifest
	recScoped := httptest.NewRecorder()
	mux.ServeHTTP(recScoped, httptest.NewRequest(http.MethodGet, "/app.webmanifest?scope=/kiosk", nil))
	if recScoped.Code != http.StatusOK {
		t.Fatalf("scoped manifest status = %d", recScoped.Code)
	}
	var scopedBody map[string]any
	if err := json.Unmarshal(recScoped.Body.Bytes(), &scopedBody); err != nil {
		t.Fatalf("json.Unmarshal scoped: %v", err)
	}
	if scopedBody["name"] != "Kiosk" {
		t.Fatalf("scoped name = %v, want Kiosk", scopedBody["name"])
	}
	if got := scopedBody["icons"].([]any)[0].(map[string]any)["src"]; got != "/static/pwa/icon-192.png?scope=/kiosk" {
		t.Fatalf("scoped icon src = %v", got)
	}
	if got := scopedBody["related_applications"].([]any)[0].(map[string]any)["url"]; got != "/app.webmanifest?scope=/kiosk" {
		t.Fatalf("scoped related url = %v", got)
	}
}

func TestFaviconHandler(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	favPath := filepath.Join(dir, "icon.png")
	if err := os.WriteFile(favPath, []byte("png-bytes"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	cfg := &PwaConfigSet{
		PwaConfig: PwaConfig{FaviconPath: favPath},
		Apps: []PwaConfig{
			{AppScope: "/missing", FaviconPath: filepath.Join(dir, "missing.ico")},
		},
	}
	_, mux := newTestApp(t, cfg)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon.ico", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || rec.Body.String() != "png-bytes" {
		t.Fatalf("favicon got code=%d ct=%q body=%q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}

	recMissing := httptest.NewRecorder()
	mux.ServeHTTP(recMissing, httptest.NewRequest(http.MethodGet, "/favicon.ico?scope=/missing", nil))
	if recMissing.Code != http.StatusNotFound {
		t.Fatalf("missing favicon status = %d, want 404", recMissing.Code)
	}
}

func TestOfflineHandler(t *testing.T) {
	t.Parallel()
	cfg := &PwaConfigSet{
		PwaConfig: PwaConfig{},
		Apps: []PwaConfig{
			{AppScope: "/custom-handler", OfflineViewName: "custom.offline"},
			{AppScope: "/custom-frag", OfflineViewName: "custom.frag"},
			{AppScope: "/missing-view", OfflineViewName: "no.such.view"},
		},
	}
	app, mux := newTestApp(t, cfg)

	app.SetItem(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<h1>Custom Handler Offline</h1>")
	}), busNamespace, busOfflineViews, "custom.offline")

	if err := httplib.Register(app, "custom.frag", httplib.HTMLFragFunc(func(*core.App, context.Context) templ.Component {
		return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
			_, err := io.WriteString(w, "<h1>Custom Frag Offline</h1>")
			return err
		})
	})); err != nil {
		t.Fatalf("Register frag: %v", err)
	}

	// Default offline page
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/offline", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "You&#39;re offline") && !strings.Contains(rec.Body.String(), "You're offline") {
		t.Fatalf("default offline got code=%d body=%q", rec.Code, rec.Body.String())
	}

	// Custom http.Handler offline view
	recH := httptest.NewRecorder()
	mux.ServeHTTP(recH, httptest.NewRequest(http.MethodGet, "/offline?scope=/custom-handler", nil))
	if recH.Code != http.StatusOK || !strings.Contains(recH.Body.String(), "Custom Handler Offline") {
		t.Fatalf("custom handler offline got code=%d body=%q", recH.Code, recH.Body.String())
	}

	// Custom HTMLFrag offline view
	recF := httptest.NewRecorder()
	mux.ServeHTTP(recF, httptest.NewRequest(http.MethodGet, "/offline?scope=/custom-frag", nil))
	if recF.Code != http.StatusOK || !strings.Contains(recF.Body.String(), "Custom Frag Offline") {
		t.Fatalf("custom frag offline got code=%d body=%q", recF.Code, recF.Body.String())
	}

	// Missing view -> 404
	recM := httptest.NewRecorder()
	mux.ServeHTTP(recM, httptest.NewRequest(http.MethodGet, "/offline?scope=/missing-view", nil))
	if recM.Code != http.StatusNotFound {
		t.Fatalf("missing view status = %d, want 404", recM.Code)
	}
}

func TestAssetLinksHandler(t *testing.T) {
	t.Parallel()
	cfg := &PwaConfigSet{
		PwaConfig: PwaConfig{
			AppPackageName:            "com.example.root",
			AppSHA256CertFingerprints: "AA:BB",
		},
		Apps: []PwaConfig{
			{AppScope: "/kiosk/", AppPackageName: "com.example.kiosk", AppSHA256CertFingerprints: "CC:DD"},
			{AppScope: "/portal/", AppPackageName: "com.example.portal"},
		},
	}
	_, mux := newTestApp(t, cfg)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/.well-known/assetlinks.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("assetlinks status = %d", rec.Code)
	}
	var entries []assetLinkEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &entries); err != nil {
		t.Fatalf("unmarshal assetlinks: %v", err)
	}
	if len(entries) != 2 || entries[0].Target.PackageName != "com.example.root" || entries[1].Target.PackageName != "com.example.kiosk" {
		t.Fatalf("unexpected entries: %+v", entries)
	}
}

func TestStaticPwaHandler(t *testing.T) {
	t.Parallel()
	rootDir := t.TempDir()
	kioskDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(rootDir, "hello.txt"), []byte("root-hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(rootDir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kioskDir, "hello.txt"), []byte("kiosk-hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &PwaConfigSet{
		PwaConfig: PwaConfig{StaticDir: rootDir},
		Apps:      []PwaConfig{{AppScope: "/kiosk", StaticDir: kioskDir}},
	}
	_, mux := newTestApp(t, cfg)

	// Root static file
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/pwa/hello.txt", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "root-hello" {
		t.Fatalf("static root file code=%d body=%q", rec.Code, rec.Body.String())
	}

	// Scoped static file
	recK := httptest.NewRecorder()
	mux.ServeHTTP(recK, httptest.NewRequest(http.MethodGet, "/static/pwa/hello.txt?scope=/kiosk", nil))
	if recK.Code != http.StatusOK || recK.Body.String() != "kiosk-hello" {
		t.Fatalf("static scoped file code=%d body=%q", recK.Code, recK.Body.String())
	}

	// Directory listing blocked (no index.html)
	recDir := httptest.NewRecorder()
	mux.ServeHTTP(recDir, httptest.NewRequest(http.MethodGet, "/static/pwa/sub", nil))
	if recDir.Code != http.StatusNotFound {
		t.Fatalf("dir listing code = %d, want 404", recDir.Code)
	}

	// Unconfigured staticDir -> 404
	_, emptyMux := newTestApp(t, &PwaConfigSet{})
	recNone := httptest.NewRecorder()
	emptyMux.ServeHTTP(recNone, httptest.NewRequest(http.MethodGet, "/static/pwa/hello.txt", nil))
	if recNone.Code != http.StatusNotFound {
		t.Fatalf("unconfigured staticDir code = %d, want 404", recNone.Code)
	}
}
