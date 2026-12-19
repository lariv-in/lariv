package lib

import (
	"html"
	"strings"

	"github.com/lariv-in/lariv/core"
)

// AppleHead renders iOS Safari standalone-app meta and link tags from cfg.
// When AppIconsApple has no non-empty Src entries, it falls back to AppIcons.
func AppleHead(cfg PwaConfig) string {
	var b strings.Builder

	statusBar := cfg.AppStatusBarColor
	if statusBar == "" {
		statusBar = "default"
	}

	b.WriteString(`<meta name="mobile-web-app-capable" content="yes">`)
	b.WriteString(`<meta name="apple-mobile-web-app-capable" content="yes">`)
	b.WriteString(`<meta name="apple-mobile-web-app-status-bar-style" content="`)
	b.WriteString(html.EscapeString(statusBar))
	b.WriteString(`">`)

	if title := cfg.ShortName(); title != "" {
		b.WriteString(`<meta name="apple-mobile-web-app-title" content="`)
		b.WriteString(html.EscapeString(title))
		b.WriteString(`">`)
	}
	if cfg.AppThemeColor != "" {
		b.WriteString(`<meta name="theme-color" content="`)
		b.WriteString(html.EscapeString(cfg.AppThemeColor))
		b.WriteString(`">`)
	}

	hasAppleIcons := false
	for _, icon := range cfg.AppIconsApple {
		if icon.Src != "" {
			hasAppleIcons = true
			break
		}
	}

	if hasAppleIcons {
		for _, icon := range cfg.AppIconsApple {
			if icon.Src == "" {
				continue
			}
			writeAppleTouchIcon(&b, icon.Src, icon.Sizes, icon.Type)
		}
	} else {
		for _, icon := range cfg.AppIcons {
			if icon.Src == "" {
				continue
			}
			writeAppleTouchIcon(&b, icon.Src, icon.Sizes, icon.Type)
		}
	}

	for _, splash := range cfg.AppSplashScreen {
		if splash.Src == "" {
			continue
		}
		b.WriteString(`<link rel="apple-touch-startup-image" href="`)
		b.WriteString(html.EscapeString(splash.Src))
		b.WriteByte('"')
		if splash.Media != "" {
			b.WriteString(` media="`)
			b.WriteString(html.EscapeString(splash.Media))
			b.WriteByte('"')
		}
		if splash.Sizes != "" {
			b.WriteString(` sizes="`)
			b.WriteString(html.EscapeString(splash.Sizes))
			b.WriteByte('"')
		}
		if splash.Type != "" {
			b.WriteString(` type="`)
			b.WriteString(html.EscapeString(splash.Type))
			b.WriteByte('"')
		}
		b.WriteByte('>')
	}

	return b.String()
}

func writeAppleTouchIcon(b *strings.Builder, src, sizes, mimeType string) {
	b.WriteString(`<link rel="apple-touch-icon" href="`)
	b.WriteString(html.EscapeString(src))
	b.WriteByte('"')
	if sizes != "" {
		b.WriteString(` sizes="`)
		b.WriteString(html.EscapeString(sizes))
		b.WriteByte('"')
	}
	if mimeType != "" {
		b.WriteString(` type="`)
		b.WriteString(html.EscapeString(mimeType))
		b.WriteByte('"')
	}
	b.WriteByte('>')
}

// PWAHeadHTML returns the combined favicon, manifest, and Apple iOS head tags for reqPath.
func PWAHeadHTML(app *core.App, reqPath string) string {
	set := currentConfigSet(app)
	cfg := set.Resolve(reqPath)

	var b strings.Builder
	if fav := FaviconHref(app, cfg); fav != "" {
		b.WriteString(`<link rel="icon" href="`)
		b.WriteString(html.EscapeString(fav))
		b.WriteString(`">`)
	}
	if manifest := ManifestHref(app, cfg); manifest != "" {
		b.WriteString(`<link rel="manifest" href="`)
		b.WriteString(html.EscapeString(manifest))
		b.WriteString(`">`)
	}
	b.WriteString(AppleHead(cfg))
	return b.String()
}
