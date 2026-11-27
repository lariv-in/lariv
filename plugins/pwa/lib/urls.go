package lib

import (
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const hexUpper = "0123456789ABCDEF"

// scopeQuery encodes scope for the ?scope= query string while keeping '/' readable.
func scopeQuery(scope string) string {
	var b strings.Builder
	b.Grow(len(scope))
	for i := 0; i < len(scope); i++ {
		c := scope[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' || c == '/' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexUpper[c>>4])
			b.WriteByte(hexUpper[c&0x0F])
		}
	}
	return b.String()
}

func manifestBasePath(app *core.App) string {
	if app != nil {
		if p, err := httplib.Path(app, routeOwner, nameManifest); err == nil && p != "" {
			return p
		}
	}
	return "/app.webmanifest"
}

func faviconBasePath(app *core.App) string {
	if app != nil {
		if p, err := httplib.Path(app, routeOwner, nameFavicon); err == nil && p != "" {
			return p
		}
	}
	return "/favicon.ico"
}

func offlineBasePath(app *core.App) string {
	if app != nil {
		if p, err := httplib.Path(app, routeOwner, nameOffline); err == nil && p != "" {
			return p
		}
	}
	return "/offline"
}

func staticBasePath(app *core.App) string {
	if app != nil {
		if p, err := httplib.Path(app, routeOwner, nameStaticRoot); err == nil && p != "" {
			return p
		}
	}
	return "/static/pwa"
}

func serviceWorkerBasePath(app *core.App) string {
	if app != nil {
		if p, err := httplib.Path(app, routeOwner, nameServiceWorker); err == nil && p != "" {
			return p
		}
	}
	return "/serviceworker.js"
}

func manifestHrefWithBase(base string, cfg PwaConfig) string {
	scope := cfg.Scope()
	if scope == "/" {
		return base
	}
	return fmt.Sprintf("%s?scope=%s", base, scopeQuery(scope))
}

// ManifestHref returns the manifest href for cfg. Root "/" stays unscoped.
func ManifestHref(app *core.App, cfg PwaConfig) string {
	return manifestHrefWithBase(manifestBasePath(app), cfg)
}

func faviconHrefWithBase(base string, cfg PwaConfig) string {
	if cfg.FaviconPath == "" {
		return ""
	}
	scope := cfg.Scope()
	if scope == "/" {
		return base
	}
	return fmt.Sprintf("%s?scope=%s", base, scopeQuery(scope))
}

// FaviconHref returns the favicon href for cfg, or "" when FaviconPath is empty.
func FaviconHref(app *core.App, cfg PwaConfig) string {
	return faviconHrefWithBase(faviconBasePath(app), cfg)
}

func offlineHrefForSWScopeWithBase(base, swScope string) string {
	scope := NormalizeScope(swScope)
	if scope == "/" {
		return base
	}
	return fmt.Sprintf("%s?scope=%s", base, scopeQuery(scope))
}

// OfflineHrefForSWScope returns the offline fallback URL for a service-worker registration scope.
func OfflineHrefForSWScope(app *core.App, swScope string) string {
	return offlineHrefForSWScopeWithBase(offlineBasePath(app), swScope)
}

func rewriteStaticSrcWithBase(staticBase, src string, cfg PwaConfig) string {
	if cfg.StaticDir == "" {
		return src
	}
	scope := cfg.Scope()
	if scope == "/" {
		return src
	}
	if !strings.HasPrefix(src, staticBase) {
		return src
	}
	if strings.Contains(src, "?") {
		return src
	}
	return fmt.Sprintf("%s?scope=%s", src, scopeQuery(scope))
}

// RewriteStaticSrc appends ?scope= to /static/pwa URLs when cfg has its own StaticDir.
func RewriteStaticSrc(app *core.App, src string, cfg PwaConfig) string {
	return rewriteStaticSrcWithBase(staticBasePath(app), src, cfg)
}

// ResolveSWScope returns the service-worker registration scope for requestPath, or "" when
// no extra path-scoped apps are configured. Non-root scopes end with "/" so the worker does
// not claim sibling paths.
func ResolveSWScope(set PwaConfigSet, requestPath string) string {
	if !set.HasExtraApps() {
		return ""
	}
	scope := set.Resolve(requestPath).Scope()
	if scope == "/" {
		return "/"
	}
	return scope + "/"
}
