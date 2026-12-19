package lib

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/pwa/lib/fragments"
)

type manifestRelatedApp struct {
	Platform string `json:"platform"`
	URL      string `json:"url,omitempty"`
	ID       string `json:"id"`
}

type manifestDocument struct {
	ID                  string                  `json:"id"`
	Name                string                  `json:"name"`
	ShortName           string                  `json:"short_name"`
	Description         string                  `json:"description"`
	ThemeColor          string                  `json:"theme_color"`
	BackgroundColor     string                  `json:"background_color"`
	Display             string                  `json:"display"`
	DisplayOverride     []string                `json:"display_override"`
	Scope               string                  `json:"scope"`
	Orientation         string                  `json:"orientation"`
	StartURL            string                  `json:"start_url"`
	Dir                 string                  `json:"dir"`
	Lang                string                  `json:"lang"`
	Icons               []PwaIconConfig         `json:"icons"`
	Shortcuts           []PwaShortcutConfig     `json:"shortcuts"`
	Screenshots         []PwaScreenshotConfig   `json:"screenshots"`
	StatusBarColor      string                  `json:"status_bar_color"`
	IconsApple          []PwaAppleIconConfig    `json:"icons_apple"`
	SplashScreen        []PwaSplashScreenConfig `json:"splash_screen"`
	RelatedApplications []manifestRelatedApp    `json:"related_applications"`
}

func manifestID(cfg PwaConfig) string {
	if cfg.AppStartURL == "" {
		return "/"
	}
	return cfg.AppStartURL
}

func buildRelatedApplications(app *core.App, cfg PwaConfig) []manifestRelatedApp {
	id := manifestID(cfg)
	apps := []manifestRelatedApp{
		{
			Platform: "webapp",
			URL:      ManifestHref(app, cfg),
			ID:       id,
		},
	}
	if cfg.AppPackageName != "" {
		apps = append(apps, manifestRelatedApp{
			Platform: "play",
			ID:       cfg.AppPackageName,
		})
	}
	return apps
}

// buildWebManifest constructs the JSON manifest document, rewriting scoped /static/pwa URLs
// and emitting non-nil empty slices for omitted array fields. IconsApple and SplashScreen are
// included alongside standard W3C fields for downstream consumers.
func buildWebManifest(app *core.App, cfg PwaConfig) manifestDocument {
	displayOverride := cfg.AppDisplayOverride
	if displayOverride == nil {
		displayOverride = []string{}
	}

	icons := make([]PwaIconConfig, len(cfg.AppIcons))
	for i, icon := range cfg.AppIcons {
		icon.Src = RewriteStaticSrc(app, icon.Src, cfg)
		if icon.Purpose == "" {
			icon.Purpose = DefaultImagePurpose
		}
		icons[i] = icon
	}

	shortcuts := cfg.AppShortcuts
	if shortcuts == nil {
		shortcuts = []PwaShortcutConfig{}
	}

	screenshots := make([]PwaScreenshotConfig, len(cfg.AppScreenshots))
	for i, shot := range cfg.AppScreenshots {
		shot.Src = RewriteStaticSrc(app, shot.Src, cfg)
		if shot.Purpose == "" {
			shot.Purpose = DefaultImagePurpose
		}
		screenshots[i] = shot
	}

	iconsApple := cfg.AppIconsApple
	if iconsApple == nil {
		iconsApple = []PwaAppleIconConfig{}
	}

	splash := cfg.AppSplashScreen
	if splash == nil {
		splash = []PwaSplashScreenConfig{}
	}

	return manifestDocument{
		ID:                  manifestID(cfg),
		Name:                cfg.AppName,
		ShortName:           cfg.ShortName(),
		Description:         cfg.AppDescription,
		ThemeColor:          cfg.AppThemeColor,
		BackgroundColor:     cfg.AppBackgroundColor,
		Display:             cfg.AppDisplay,
		DisplayOverride:     displayOverride,
		Scope:               cfg.AppScope,
		Orientation:         cfg.AppOrientation,
		StartURL:            cfg.AppStartURL,
		Dir:                 cfg.AppDir,
		Lang:                cfg.AppLang,
		Icons:               icons,
		Shortcuts:           shortcuts,
		Screenshots:         screenshots,
		StatusBarColor:      cfg.AppStatusBarColor,
		IconsApple:          iconsApple,
		SplashScreen:        splash,
		RelatedApplications: buildRelatedApplications(app, cfg),
	}
}

func manifestHandler(app *core.App) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		set := currentConfigSet(app)
		cfg := set.ResolveScopeQuery(r.URL.Query().Get("scope"))
		body, err := json.Marshal(buildWebManifest(app, cfg))
		if err != nil {
			log.Printf("pwa: marshal webmanifest: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})
}

func faviconContentType(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".png":
		return "image/png"
	case ".svg":
		return "image/svg+xml"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	default:
		return "image/x-icon"
	}
}

func faviconHandler(app *core.App) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		set := currentConfigSet(app)
		cfg := set.ResolveScopeQuery(r.URL.Query().Get("scope"))
		serveFavicon(w, cfg)
	})
}

func serveFavicon(w http.ResponseWriter, cfg PwaConfig) {
	if cfg.FaviconPath == "" {
		log.Printf("pwa: faviconPath not configured; returning 404")
		w.WriteHeader(http.StatusNotFound)
		return
	}
	info, err := os.Stat(cfg.FaviconPath)
	if err != nil || !info.Mode().IsRegular() {
		log.Printf("pwa: faviconPath %q not found", cfg.FaviconPath)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	data, err := os.ReadFile(cfg.FaviconPath)
	if err != nil {
		log.Printf("pwa: failed reading faviconPath %q: %v", cfg.FaviconPath, err)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", faviconContentType(cfg.FaviconPath))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func writeJavaScript(w http.ResponseWriter, src string) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(src))
}

func serviceWorkerHandler(app *core.App) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJavaScript(w, EntryScript(app))
	})
}

func serviceWorkerModuleHandler(app *core.App) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		modPath := r.URL.Path
		if rel := r.PathValue("path"); rel != "" {
			modPath = "/sw/" + rel
		}
		src, ok := LookupServiceWorker(app, modPath)
		if !ok {
			log.Printf("pwa: service worker module %q not registered", modPath)
			http.NotFound(w, r)
			return
		}
		writeJavaScript(w, src)
	})
}

// offlineHandler resolves OfflineViewName in pwa.offline_views (http.Handler or HandlerFunc),
// then html_frags, returning 404 when a configured name is missing. Only an empty OfflineViewName
// renders fragments.DefaultOffline.
func offlineHandler(app *core.App) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		set := currentConfigSet(app)
		cfg := set.ResolveScopeQuery(r.URL.Query().Get("scope"))

		if cfg.OfflineViewName != "" {
			if views, ok := app.GetItem[*map[string]any](busNamespace, busOfflineViews); ok && views != nil {
				if raw, found := (*views)[cfg.OfflineViewName]; found {
					switch h := raw.(type) {
					case http.Handler:
						h.ServeHTTP(w, r)
						return
					case func(http.ResponseWriter, *http.Request):
						h(w, r)
						return
					}
				}
			}
			if frags, err := httplib.FromApp(app); err == nil {
				if frag, found := frags[cfg.OfflineViewName]; found && frag != nil {
					req := r.WithContext(httplib.ContextWithApp(r.Context(), app))
					httplib.HTMLFragHandler(cfg.OfflineViewName).ServeHTTP(w, req)
					return
				}
			}
			log.Printf("pwa: offlineViewName %q not found in offline_views or html_frags", cfg.OfflineViewName)
			http.NotFound(w, r)
			return
		}

		var buf bytes.Buffer
		if err := fragments.DefaultOffline().Render(r.Context(), &buf); err != nil {
			log.Printf("pwa: render default offline page: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
	})
}

type assetLinkTarget struct {
	Namespace              string   `json:"namespace"`
	PackageName            string   `json:"package_name"`
	SHA256CertFingerprints []string `json:"sha256_cert_fingerprints"`
}

type assetLinkEntry struct {
	Relation []string        `json:"relation"`
	Target   assetLinkTarget `json:"target"`
}

func assetLinksHandler(app *core.App) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		set := currentConfigSet(app)
		entries := []assetLinkEntry{}
		for _, cfg := range set.AllApps() {
			if cfg.AppPackageName == "" || cfg.AppSHA256CertFingerprints == "" {
				continue
			}
			entries = append(entries, assetLinkEntry{
				Relation: []string{
					"delegate_permission/common.handle_all_urls",
					"delegate_permission/common.get_login_creds",
				},
				Target: assetLinkTarget{
					Namespace:              "android_app",
					PackageName:            cfg.AppPackageName,
					SHA256CertFingerprints: []string{cfg.AppSHA256CertFingerprints},
				},
			})
		}
		body, err := json.Marshal(entries)
		if err != nil {
			log.Printf("pwa: marshal assetlinks: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})
}

// resolveStaticDir resolves cfg.StaticDir; relative paths are joined to os.Executable()'s directory.
func resolveStaticDir(cfg PwaConfig) (string, bool) {
	if cfg.StaticDir == "" {
		log.Printf("pwa: staticDir not configured; returning 404")
		return "", false
	}
	dir := cfg.StaticDir
	if !filepath.IsAbs(dir) {
		exe, err := os.Executable()
		if err != nil {
			log.Printf("pwa: failed resolving executable path for staticDir %q: %v", cfg.StaticDir, err)
			return "", false
		}
		dir = filepath.Join(filepath.Dir(exe), dir)
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		log.Printf("pwa: staticDir %q is not an accessible directory", dir)
		return "", false
	}
	return dir, true
}

// noDirListingFS disables http.FileServer directory listings unless the directory contains index.html.
type noDirListingFS struct {
	fs http.FileSystem
}

func (n noDirListingFS) Open(name string) (http.File, error) {
	f, err := n.fs.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if info.IsDir() {
		_ = f.Close()
		indexPath := strings.TrimRight(name, "/") + "/index.html"
		idx, idxErr := n.fs.Open(indexPath)
		if idxErr != nil {
			return nil, os.ErrNotExist
		}
		return idx, nil
	}
	return f, nil
}

func staticPwaHandler(app *core.App) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		set := currentConfigSet(app)
		cfg := set.ResolveScopeQuery(r.URL.Query().Get("scope"))
		dir, ok := resolveStaticDir(cfg)
		if !ok {
			http.NotFound(w, r)
			return
		}
		serveStaticFromDir(dir, w, r)
	})
}

func serveStaticFromDir(dir string, w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimLeft(r.PathValue("path"), "/")
	req := r.Clone(r.Context())
	urlCopy := *r.URL
	urlCopy.Path = "/" + rel
	req.URL = &urlCopy
	http.FileServer(noDirListingFS{fs: http.Dir(dir)}).ServeHTTP(w, req)
}
