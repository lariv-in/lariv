package lib

import (
	"log"
	"strings"
	"sync"

	"github.com/lariv-in/lariv/core"
)

// DefaultImagePurpose is the W3C ImageResource purpose fallback ("any").
const DefaultImagePurpose = "any"

// NormalizeScope normalizes a scope to a leading-slash path prefix without a trailing slash (except "/").
func NormalizeScope(scope string) string {
	trimmed := strings.TrimSpace(scope)
	if trimmed == "" || trimmed == "/" {
		return "/"
	}
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	trimmed = strings.TrimRight(trimmed, "/")
	if trimmed == "" {
		return "/"
	}
	return trimmed
}

// ScopeMatches reports whether reqPath falls inside scope after normalization.
// Root "/" matches every path.
func ScopeMatches(reqPath, scope string) bool {
	norm := NormalizeScope(scope)
	if norm == "/" {
		return true
	}
	if reqPath == "" {
		reqPath = "/"
	}
	return reqPath == norm || strings.HasPrefix(reqPath, norm+"/")
}

// PwaIconConfig describes one W3C manifest icon entry.
type PwaIconConfig struct {
	Src     string `toml:"src" json:"src"`
	Sizes   string `toml:"sizes" json:"sizes"`
	Type    string `toml:"type" json:"type,omitempty"`
	Purpose string `toml:"purpose" json:"purpose"`
}

// PwaAppleIconConfig describes one apple-touch-icon entry.
type PwaAppleIconConfig struct {
	Src   string `toml:"src" json:"src"`
	Sizes string `toml:"sizes" json:"sizes"`
	Type  string `toml:"type" json:"type,omitempty"`
}

// PwaSplashScreenConfig describes one apple-touch-startup-image entry.
type PwaSplashScreenConfig struct {
	Src   string `toml:"src" json:"src"`
	Media string `toml:"media" json:"media"`
	Type  string `toml:"type" json:"type,omitempty"`
	Sizes string `toml:"sizes" json:"sizes,omitempty"`
}

// PwaShortcutConfig describes one W3C manifest shortcut entry.
type PwaShortcutConfig struct {
	Name        string `toml:"name" json:"name"`
	URL         string `toml:"url" json:"url"`
	Description string `toml:"description" json:"description,omitempty"`
}

// PwaScreenshotConfig describes one W3C manifest screenshot entry.
type PwaScreenshotConfig struct {
	Src        string `toml:"src" json:"src"`
	Sizes      string `toml:"sizes" json:"sizes,omitempty"`
	Type       string `toml:"type" json:"type,omitempty"`
	Purpose    string `toml:"purpose" json:"purpose"`
	FormFactor string `toml:"form_factor" json:"form_factor,omitempty"`
}

// PwaConfig configures /app.webmanifest, /offline, /favicon.ico, and /static/pwa for one app scope.
type PwaConfig struct {
	// OfflineViewName selects a custom handler in pwa.offline_views or fallback fragment in html_frags.
	// When empty, /offline renders fragments.DefaultOffline.
	OfflineViewName string `toml:"offlineViewName" json:"offlineViewName,omitempty"`
	// StaticDir is the filesystem directory served under /static/pwa. Relative paths resolve against
	// the executable directory (os.Executable), not the current working directory.
	StaticDir string `toml:"staticDir" json:"staticDir,omitempty"`
	// FaviconPath is the filesystem path served at /favicon.ico.
	FaviconPath               string                  `toml:"faviconPath" json:"faviconPath,omitempty"`
	AppName                   string                  `toml:"PWA_APP_NAME" json:"PWA_APP_NAME"`
	AppShortName              string                  `toml:"PWA_APP_SHORT_NAME" json:"PWA_APP_SHORT_NAME"`
	AppDescription            string                  `toml:"PWA_APP_DESCRIPTION" json:"PWA_APP_DESCRIPTION"`
	AppThemeColor             string                  `toml:"PWA_APP_THEME_COLOR" json:"PWA_APP_THEME_COLOR"`
	AppBackgroundColor        string                  `toml:"PWA_APP_BACKGROUND_COLOR" json:"PWA_APP_BACKGROUND_COLOR"`
	AppDisplay                string                  `toml:"PWA_APP_DISPLAY" json:"PWA_APP_DISPLAY"`
	AppDisplayOverride        []string                `toml:"PWA_APP_DISPLAY_OVERRIDE" json:"PWA_APP_DISPLAY_OVERRIDE"`
	AppScope                  string                  `toml:"PWA_APP_SCOPE" json:"PWA_APP_SCOPE"`
	AppOrientation            string                  `toml:"PWA_APP_ORIENTATION" json:"PWA_APP_ORIENTATION"`
	AppStartURL               string                  `toml:"PWA_APP_START_URL" json:"PWA_APP_START_URL"`
	AppPackageName            string                  `toml:"PWA_APP_PACKAGE_NAME" json:"PWA_APP_PACKAGE_NAME"`
	AppSHA256CertFingerprints string                  `toml:"PWA_APP_SHA256_CERT_FINGERPRINTS" json:"PWA_APP_SHA256_CERT_FINGERPRINTS"`
	AppStatusBarColor         string                  `toml:"PWA_APP_STATUS_BAR_COLOR" json:"PWA_APP_STATUS_BAR_COLOR"`
	AppIcons                  []PwaIconConfig         `toml:"PWA_APP_ICONS" json:"PWA_APP_ICONS"`
	AppIconsApple             []PwaAppleIconConfig    `toml:"PWA_APP_ICONS_APPLE" json:"PWA_APP_ICONS_APPLE"`
	AppSplashScreen           []PwaSplashScreenConfig `toml:"PWA_APP_SPLASH_SCREEN" json:"PWA_APP_SPLASH_SCREEN"`
	AppDir                    string                  `toml:"PWA_APP_DIR" json:"PWA_APP_DIR"`
	AppLang                   string                  `toml:"PWA_APP_LANG" json:"PWA_APP_LANG"`
	AppShortcuts              []PwaShortcutConfig     `toml:"PWA_APP_SHORTCUTS" json:"PWA_APP_SHORTCUTS"`
	AppScreenshots            []PwaScreenshotConfig   `toml:"PWA_APP_SCREENSHOTS" json:"PWA_APP_SCREENSHOTS"`
}

// ShortName returns AppShortName when non-empty, otherwise AppName.
func (c PwaConfig) ShortName() string {
	if c.AppShortName == "" {
		return c.AppName
	}
	return c.AppShortName
}

// Scope returns the normalized AppScope ("/" when empty).
func (c PwaConfig) Scope() string {
	return NormalizeScope(c.AppScope)
}

// sanitized clones icon/screenshot slices and defaults empty Purpose fields to DefaultImagePurpose.
func (c PwaConfig) sanitized() PwaConfig {
	if len(c.AppIcons) > 0 {
		icons := make([]PwaIconConfig, len(c.AppIcons))
		copy(icons, c.AppIcons)
		for i := range icons {
			if icons[i].Purpose == "" {
				icons[i].Purpose = DefaultImagePurpose
			}
		}
		c.AppIcons = icons
	}
	if len(c.AppScreenshots) > 0 {
		shots := make([]PwaScreenshotConfig, len(c.AppScreenshots))
		copy(shots, c.AppScreenshots)
		for i := range shots {
			if shots[i].Purpose == "" {
				shots[i].Purpose = DefaultImagePurpose
			}
		}
		c.AppScreenshots = shots
	}
	return c
}

// PwaConfigSet holds the root [pwa] configuration plus optional [[pwa.apps]] extras.
type PwaConfigSet struct {
	PwaConfig
	Apps []PwaConfig `toml:"apps" json:"apps"`
}

// Sanitize applies image-resource defaults and deduplicates extra-app scopes (first wins).
func (s PwaConfigSet) Sanitize() PwaConfigSet {
	s.PwaConfig = s.PwaConfig.sanitized()
	seen := make(map[string]struct{}, len(s.Apps))
	unique := make([]PwaConfig, 0, len(s.Apps))
	for _, extra := range s.Apps {
		scope := extra.Scope()
		if _, dup := seen[scope]; dup {
			log.Printf("pwa: duplicate PWA_APP_SCOPE %q in [[pwa.apps]]; keeping the first", scope)
			continue
		}
		seen[scope] = struct{}{}
		unique = append(unique, extra.sanitized())
	}
	s.Apps = unique
	return s
}

// Resolve picks the longest matching scope for requestPath across root and extra apps.
func (s PwaConfigSet) Resolve(requestPath string) PwaConfig {
	best := s.PwaConfig
	bestFound := false
	bestLen := 0

	candidates := make([]PwaConfig, 0, 1+len(s.Apps))
	candidates = append(candidates, s.PwaConfig)
	candidates = append(candidates, s.Apps...)

	for _, candidate := range candidates {
		scope := candidate.Scope()
		if !ScopeMatches(requestPath, scope) {
			continue
		}
		l := len(scope)
		if scope == "/" {
			l = 0
		}
		if !bestFound || l > bestLen {
			best = candidate
			bestFound = true
			bestLen = l
		}
	}
	return best
}

// ResolveScopeQuery resolves an explicit scope query (e.g. ?scope=/kiosk), falling back to root.
func (s PwaConfigSet) ResolveScopeQuery(scope string) PwaConfig {
	if scope == "" {
		return s.PwaConfig
	}
	want := NormalizeScope(scope)
	if s.PwaConfig.Scope() == want {
		return s.PwaConfig
	}
	for _, extra := range s.Apps {
		if extra.Scope() == want {
			return extra
		}
	}
	return s.PwaConfig
}

// HasExtraApps reports whether extra path-scoped apps are configured.
func (s PwaConfigSet) HasExtraApps() bool {
	return len(s.Apps) > 0
}

// AllApps returns root followed by every extra app.
func (s PwaConfigSet) AllApps() []PwaConfig {
	out := make([]PwaConfig, 0, 1+len(s.Apps))
	out = append(out, s.PwaConfig)
	out = append(out, s.Apps...)
	return out
}

// configHolder lazily sanitizes the *PwaConfigSet populated by lariv.config during Run.
type configHolder struct {
	app  *core.App
	once sync.Once
	set  PwaConfigSet
}

func (h *configHolder) get() PwaConfigSet {
	h.once.Do(func() {
		if h.app == nil {
			h.set = (PwaConfigSet{}).Sanitize()
			return
		}
		if raw, ok := h.app.GetItem[*PwaConfigSet]("config", busNamespace); ok && raw != nil {
			h.set = raw.Sanitize()
			return
		}
		h.set = (PwaConfigSet{}).Sanitize()
	})
	return h.set
}

// currentConfigSet returns the lazily sanitized *PwaConfigSet from configHolder, falling back
// to raw config.pwa or an empty sanitized config set when no holder is registered.
func currentConfigSet(app *core.App) PwaConfigSet {
	if app == nil {
		return (PwaConfigSet{}).Sanitize()
	}
	if holder, ok := app.GetItem[*configHolder](busNamespace, busConfigHolder); ok && holder != nil {
		return holder.get()
	}
	if raw, ok := app.GetItem[*PwaConfigSet]("config", busNamespace); ok && raw != nil {
		return raw.Sanitize()
	}
	return (PwaConfigSet{}).Sanitize()
}
