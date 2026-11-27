package lib

import (
	"testing"

	"github.com/BurntSushi/toml"
)

func TestNormalizeScopeTrimsAndPrefixes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in, want string
	}{
		{"", "/"},
		{"/", "/"},
		{"kiosk", "/kiosk"},
		{"/kiosk/", "/kiosk"},
		{"/kiosk/orders/", "/kiosk/orders"},
	}
	for _, tc := range cases {
		if got := NormalizeScope(tc.in); got != tc.want {
			t.Errorf("NormalizeScope(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestScopeMatchesPrefixBoundaries(t *testing.T) {
	t.Parallel()
	if !ScopeMatches("/anything", "/") {
		t.Fatal("/ should match /anything")
	}
	if !ScopeMatches("/kiosk", "/kiosk") || !ScopeMatches("/kiosk/", "/kiosk") || !ScopeMatches("/kiosk/orders", "/kiosk") {
		t.Fatal("expected /kiosk prefix matches")
	}
	if ScopeMatches("/kioskette", "/kiosk") || ScopeMatches("/other", "/kiosk") {
		t.Fatal("expected non-prefix paths not to match /kiosk")
	}
}

func TestResolvePicksLongestMatchingScope(t *testing.T) {
	t.Parallel()
	set := PwaConfigSet{
		PwaConfig: PwaConfig{AppName: "Root", AppScope: "/"},
		Apps: []PwaConfig{
			{AppName: "Kiosk", AppScope: "/kiosk/"},
			{AppName: "Orders", AppScope: "/kiosk/orders/"},
		},
	}
	if got := set.Resolve("/dashboard").AppName; got != "Root" {
		t.Fatalf("Resolve(/dashboard) = %q, want Root", got)
	}
	if got := set.Resolve("/kiosk").AppName; got != "Kiosk" {
		t.Fatalf("Resolve(/kiosk) = %q, want Kiosk", got)
	}
	if got := set.Resolve("/kiosk/orders/1").AppName; got != "Orders" {
		t.Fatalf("Resolve(/kiosk/orders/1) = %q, want Orders", got)
	}
	if got := set.Resolve("/kioskette").AppName; got != "Root" {
		t.Fatalf("Resolve(/kioskette) = %q, want Root", got)
	}
}

func TestResolveWithoutExtraAppsAlwaysUsesRoot(t *testing.T) {
	t.Parallel()
	set := PwaConfigSet{
		PwaConfig: PwaConfig{AppName: "Only", AppScope: "/portal/"},
	}
	for _, p := range []string{"/", "/portal/home", "/other"} {
		if got := set.Resolve(p).AppName; got != "Only" {
			t.Fatalf("Resolve(%q) = %q, want Only", p, got)
		}
	}
}

func TestResolveScopeQueryFallsBackToRoot(t *testing.T) {
	t.Parallel()
	set := PwaConfigSet{
		PwaConfig: PwaConfig{AppName: "Root", AppScope: "/"},
		Apps:      []PwaConfig{{AppName: "Kiosk", AppScope: "/kiosk/"}},
	}
	if got := set.ResolveScopeQuery("").AppName; got != "Root" {
		t.Fatalf("empty = %q, want Root", got)
	}
	if got := set.ResolveScopeQuery("/kiosk/").AppName; got != "Kiosk" {
		t.Fatalf("/kiosk/ = %q, want Kiosk", got)
	}
	if got := set.ResolveScopeQuery("/missing").AppName; got != "Root" {
		t.Fatalf("/missing = %q, want Root", got)
	}
}

func TestSanitizeDropsDuplicateScopesAndAppliesDefaults(t *testing.T) {
	t.Parallel()
	set := PwaConfigSet{
		PwaConfig: PwaConfig{
			AppIcons:       []PwaIconConfig{{Src: "/icon.png"}},
			AppScreenshots: []PwaScreenshotConfig{{Src: "/shot.png"}},
		},
		Apps: []PwaConfig{
			{AppName: "First", AppScope: "/kiosk/"},
			{AppName: "Second", AppScope: "/kiosk"},
		},
	}.Sanitize()

	if len(set.Apps) != 1 || set.Apps[0].AppName != "First" {
		t.Fatalf("Apps = %+v, want [First]", set.Apps)
	}
	if set.AppIcons[0].Purpose != "any" {
		t.Fatalf("icon purpose = %q, want any", set.AppIcons[0].Purpose)
	}
	if set.AppScreenshots[0].Purpose != "any" {
		t.Fatalf("screenshot purpose = %q, want any", set.AppScreenshots[0].Purpose)
	}
}

func TestTOMLDecodingMatchesConfigPluginBehavior(t *testing.T) {
	t.Parallel()
	rawTOML := `
[pwa]
PWA_APP_NAME = "Lariv"
PWA_APP_SHORT_NAME = "Lariv"
PWA_APP_SCOPE = "/"
PWA_APP_DISPLAY = "standalone"
PWA_APP_DISPLAY_OVERRIDE = ["window-controls-overlay", "standalone"]
staticDir = "./pwa_static"
faviconPath = "./pwa_static/favicon.ico"
offlineViewName = "custom.offline"

[[pwa.PWA_APP_ICONS]]
src = "/static/pwa/icon-192.png"
sizes = "192x192"
type = "image/png"

[[pwa.apps]]
PWA_APP_NAME = "Kiosk"
PWA_APP_SCOPE = "/kiosk/"
staticDir = "./kiosk_static"
`
	var parsed map[string]toml.Primitive
	meta, err := toml.Decode(rawTOML, &parsed)
	if err != nil {
		t.Fatalf("toml.Decode: %v", err)
	}
	var set PwaConfigSet
	if err := meta.PrimitiveDecode(parsed["pwa"], &set); err != nil {
		t.Fatalf("PrimitiveDecode: %v", err)
	}
	set = set.Sanitize()

	if set.AppName != "Lariv" || set.StaticDir != "./pwa_static" || set.FaviconPath != "./pwa_static/favicon.ico" || set.OfflineViewName != "custom.offline" {
		t.Fatalf("unexpected root config: %+v", set.PwaConfig)
	}
	if len(set.AppDisplayOverride) != 2 || set.AppDisplayOverride[0] != "window-controls-overlay" {
		t.Fatalf("AppDisplayOverride = %+v", set.AppDisplayOverride)
	}
	if len(set.AppIcons) != 1 || set.AppIcons[0].Purpose != "any" {
		t.Fatalf("AppIcons = %+v", set.AppIcons)
	}
	if len(set.Apps) != 1 || set.Apps[0].AppName != "Kiosk" || set.Apps[0].Scope() != "/kiosk" {
		t.Fatalf("Apps = %+v", set.Apps)
	}

	// Missing [pwa] section in config.toml should decode cleanly without error.
	var emptyParsed map[string]toml.Primitive
	emptyMeta, err := toml.Decode("", &emptyParsed)
	if err != nil {
		t.Fatalf("toml.Decode empty: %v", err)
	}
	var emptySet PwaConfigSet
	if err := emptyMeta.PrimitiveDecode(emptyParsed["pwa"], &emptySet); err != nil {
		t.Fatalf("PrimitiveDecode missing section: %v", err)
	}
}
