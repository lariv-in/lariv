package lib

import (
	"strings"
	"testing"
)

func TestAppleHeadEmitsIOSStandaloneTags(t *testing.T) {
	t.Parallel()
	out := AppleHead(PwaConfig{
		AppName:           "Lariv",
		AppThemeColor:     "#0f172a",
		AppStatusBarColor: "black-translucent",
		AppIconsApple: []PwaAppleIconConfig{
			{Src: "/static/pwa/apple-touch-icon.png", Sizes: "180x180", Type: "image/png"},
		},
		AppSplashScreen: []PwaSplashScreenConfig{
			{Src: "/static/pwa/splash.png", Media: "(device-width: 430px) and (device-height: 932px)"},
		},
	})
	for _, want := range []string{
		`name="mobile-web-app-capable" content="yes"`,
		`name="apple-mobile-web-app-capable" content="yes"`,
		`name="apple-mobile-web-app-title" content="Lariv"`,
		`name="apple-mobile-web-app-status-bar-style" content="black-translucent"`,
		`name="theme-color" content="#0f172a"`,
		`rel="apple-touch-icon" href="/static/pwa/apple-touch-icon.png" sizes="180x180" type="image/png"`,
		`rel="apple-touch-startup-image" href="/static/pwa/splash.png" media="(device-width: 430px) and (device-height: 932px)"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("AppleHead output %q missing %q", out, want)
		}
	}
}

func TestAppleHeadFallsBackToManifestIconsAndDefaultStatusBar(t *testing.T) {
	t.Parallel()
	out := AppleHead(PwaConfig{
		AppIcons: []PwaIconConfig{
			{Src: "/static/pwa/icon-192.png", Sizes: "192x192"},
		},
	})
	if !strings.Contains(out, `content="default"`) {
		t.Fatalf("missing default status bar in %q", out)
	}
	if strings.Contains(out, `name="apple-mobile-web-app-title"`) {
		t.Fatalf("unexpected empty title tag in %q", out)
	}
	if strings.Contains(out, `name="theme-color"`) {
		t.Fatalf("unexpected empty theme-color tag in %q", out)
	}
	if !strings.Contains(out, `rel="apple-touch-icon" href="/static/pwa/icon-192.png" sizes="192x192"`) {
		t.Fatalf("missing fallback apple-touch-icon in %q", out)
	}
	if strings.Contains(out, `type=""`) {
		t.Fatalf("unexpected empty type attr in %q", out)
	}
}

func TestAppleHeadPrefersShortNameAndEscapesAttributes(t *testing.T) {
	t.Parallel()
	out := AppleHead(PwaConfig{
		AppName:      "Lariv Progressive Web App",
		AppShortName: `Lariv "Pro"`,
	})
	if !strings.Contains(out, `content="Lariv &#34;Pro&#34;"`) {
		t.Fatalf("expected escaped short name in %q", out)
	}
	if strings.Contains(out, "Lariv Progressive Web App") {
		t.Fatalf("unexpected full AppName when AppShortName is set: %q", out)
	}
}
