package lib

import (
	"testing"

	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestRootScopeURLsStayUnscoped(t *testing.T) {
	t.Parallel()
	app, _ := newTestApp(t, nil)
	cfg := PwaConfig{AppScope: "/", FaviconPath: "icon.ico"}
	if got := ManifestHref(app, cfg); got != "/app.webmanifest" {
		t.Fatalf("ManifestHref = %q", got)
	}
	if got := FaviconHref(app, cfg); got != "/favicon.ico" {
		t.Fatalf("FaviconHref = %q", got)
	}
	if got := OfflineHrefForSWScope(app, "/"); got != "/offline" {
		t.Fatalf("OfflineHrefForSWScope = %q", got)
	}
	if got := FaviconHref(app, PwaConfig{AppScope: "/"}); got != "" {
		t.Fatalf("expected empty FaviconHref when FaviconPath empty, got %q", got)
	}
}

func TestNestedScopeURLsCarryQuery(t *testing.T) {
	t.Parallel()
	app, _ := newTestApp(t, nil)
	cfg := PwaConfig{
		AppScope:    "/kiosk/",
		FaviconPath: "icon.ico",
		StaticDir:   "kiosk-pwa",
	}
	if got := ManifestHref(app, cfg); got != "/app.webmanifest?scope=/kiosk" {
		t.Fatalf("ManifestHref = %q", got)
	}
	if got := FaviconHref(app, cfg); got != "/favicon.ico?scope=/kiosk" {
		t.Fatalf("FaviconHref = %q", got)
	}
	if got := OfflineHrefForSWScope(app, "/kiosk/"); got != "/offline?scope=/kiosk" {
		t.Fatalf("OfflineHrefForSWScope = %q", got)
	}
	if got := RewriteStaticSrc(app, "/static/pwa/icon-192.png", cfg); got != "/static/pwa/icon-192.png?scope=/kiosk" {
		t.Fatalf("RewriteStaticSrc = %q", got)
	}
	if got := RewriteStaticSrc(app, "https://cdn.example/icon.png", cfg); got != "https://cdn.example/icon.png" {
		t.Fatalf("RewriteStaticSrc external = %q", got)
	}
	if got := RewriteStaticSrc(app, "/static/pwa/icon.png?v=1", cfg); got != "/static/pwa/icon.png?v=1" {
		t.Fatalf("RewriteStaticSrc already has query = %q", got)
	}
}

func TestResolveSWScope(t *testing.T) {
	t.Parallel()
	single := PwaConfigSet{PwaConfig: PwaConfig{AppScope: "/kiosk"}}
	if got := ResolveSWScope(single, "/kiosk"); got != "" {
		t.Fatalf("single app sw scope = %q, want empty", got)
	}

	multi := PwaConfigSet{
		PwaConfig: PwaConfig{AppScope: "/"},
		Apps:      []PwaConfig{{AppScope: "/kiosk/"}},
	}
	if got := ResolveSWScope(multi, "/dashboard"); got != "/" {
		t.Fatalf("root sw scope = %q, want /", got)
	}
	if got := ResolveSWScope(multi, "/kiosk"); got != "/kiosk/" {
		t.Fatalf("kiosk sw scope = %q, want /kiosk/", got)
	}
}

func TestRelocatedRoutesResolveUpdatedPaths(t *testing.T) {
	t.Parallel()
	app, _ := newTestApp(t, nil)
	if err := httplib.RelocateOwner(app, routeOwner, "/portal"); err != nil {
		t.Fatalf("RelocateOwner: %v", err)
	}
	cfg := PwaConfig{AppScope: "/kiosk/", FaviconPath: "icon.ico"}
	if got := ManifestHref(app, cfg); got != "/portal/app.webmanifest?scope=/kiosk" {
		t.Fatalf("relocated ManifestHref = %q", got)
	}
	if got := FaviconHref(app, cfg); got != "/portal/favicon.ico?scope=/kiosk" {
		t.Fatalf("relocated FaviconHref = %q", got)
	}
}
