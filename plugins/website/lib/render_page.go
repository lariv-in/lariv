package lib

import (
	"bytes"
	"context"
	"html/template"
	"log"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/lariv-in/lariv/core"
	grapejs "github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
)

// RawFileTheme skips html/template execution and streams the VNode bytes as-is with content type.
const RawFileTheme = "raw"

var templateExts = map[string]struct{}{
	".html": {},
	".tmpl": {},
	".htm":  {},
	".js":   {},
	".css":  {},
	".txt":  {},
	".md":   {},
	".json": {},
	".yaml": {},
	".yml":  {},
}

func isTemplateExt(name string) bool {
	ext := strings.ToLower(path.Ext(strings.TrimSpace(name)))
	_, ok := templateExts[ext]
	return ok
}

func contentTypeForFilename(name string) string {
	ext := strings.ToLower(path.Ext(strings.TrimSpace(name)))
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	switch ext {
	case ".lottie":
		return "application/zip"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	case ".ttf":
		return "font/ttf"
	case ".otf":
		return "font/otf"
	case ".svg":
		return "image/svg+xml"
	case ".webp":
		return "image/webp"
	case ".avif":
		return "image/avif"
	case ".ico":
		return "image/x-icon"
	case ".mjs", ".cjs":
		return "text/javascript; charset=utf-8"
	case ".wasm":
		return "application/wasm"
	case ".map":
		return "application/json"
	case ".webmanifest":
		return "application/manifest+json"
	default:
		return "application/octet-stream"
	}
}

// renderCachedRoute serves a matched route: raw files stream straight from the VFS,
// while template routes clone BaseTmpl, execute with per-request funcs, and apply
// GrapesJS theme asset, dotLottie, and navbar logo post-processing.
func renderCachedRoute(ctx context.Context, app *core.App, cr *CachedRoute, w http.ResponseWriter, r *http.Request) {
	if cr == nil {
		http.NotFound(w, r)
		return
	}
	if cr.RawFile {
		streamVNodeFile(ctx, app, cr.Route.PageID, w, r)
		return
	}
	if cr.ParseErr != nil || cr.BaseTmpl == nil {
		if cr.BaseTmpl == nil && cr.ParseErr == nil {
			// Route exists without a precompiled template (e.g. direct call); try streaming file fallback.
			streamVNodeFile(ctx, app, cr.Route.PageID, w, r)
			return
		}
		if cr.ParseErr != nil {
			log.Printf("website: template parse error for route %q (%s): %v", cr.Route.Path, cr.MainName, cr.ParseErr)
		}
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}

	rendered, err := executeCachedTemplate(ctx, app, cr, r)
	if err != nil {
		log.Printf("website: template render error for route %q (%s): %v", cr.Route.Path, cr.MainName, err)
		http.Error(w, "template render failed", http.StatusInternalServerError)
		return
	}

	cache := CacheFromApp(app)
	if strings.TrimSpace(cr.Route.Theme) != "" {
		if theme, ok := resolveEffectiveTheme(ctx, app, cache, cr.Route.Theme); ok {
			rendered = grapejs.InjectThemeAssets(rendered, cr.Route.Theme, theme)
		}
	}
	rendered = grapejs.InjectDotLottieScript(rendered)
	rendered = grapejs.FixNavbarLogos(rendered)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(rendered))
}

func executeCachedTemplate(ctx context.Context, app *core.App, cr *CachedRoute, r *http.Request) (string, error) {
	return executeTemplateWithParams(ctx, app, cr.BaseTmpl, cr.MainName, r, nil)
}

func executeTemplateWithParams(ctx context.Context, app *core.App, baseTmpl *template.Template, mainName string, r *http.Request, pathParams map[string]string) (string, error) {
	cloned, err := baseTmpl.Clone()
	if err != nil {
		return "", err
	}
	pool, _ := dbPool(app)
	reqPath := r.URL.Path
	if reqPath == "" {
		reqPath = "/"
	}
	funcs := requestTemplateFuncs(ctx, app, pool, reqPath, r.URL.Query(), extraTemplateFuncs(app))
	cloned = cloned.Funcs(funcs)

	if pathParams == nil {
		pathParams = map[string]string{}
	}
	chrome := resolveTemplateChrome(app, reqPath)
	data := map[string]any{
		"Path":            reqPath,
		"Slug":            computeSlug(reqPath),
		"Title":           chrome.Title,
		"AppManifestPath": chrome.AppManifestPath,
		"FaviconPath":     chrome.FaviconPath,
		"path_params":     pathParams,
	}

	var buf bytes.Buffer
	if err := executeNamedOrRoot(cloned, &buf, mainName, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func executeNamedOrRoot(tmpl *template.Template, buf *bytes.Buffer, mainName string, data any) error {
	if mainName != "" {
		if found := tmpl.Lookup(mainName); found != nil {
			return tmpl.ExecuteTemplate(buf, mainName, data)
		}
	}
	return tmpl.Execute(buf, data)
}
