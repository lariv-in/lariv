package lib

import (
	"strings"

	"github.com/lariv-in/lariv/core"
)

// WebsiteConfig configures the [website] section of the application config.
type WebsiteConfig struct {
	// NewPageRootDir is the filesystem VNode path where "Create new HTML file" creates pages.
	NewPageRootDir string `toml:"newPageRootDir" json:"newPageRootDir"`
	// AssetsDir is the filesystem VNode path where GrapesJS AssetManager uploads are stored.
	// When empty, ResolvedAssetsDir falls back to "{NewPageRootDir}/assets" or "assets".
	AssetsDir string `toml:"assetsDir" json:"assetsDir"`
}

func defaultWebsiteConfig() *WebsiteConfig {
	return &WebsiteConfig{}
}

// Config reads the live WebsiteConfig from core.App.
func Config(app *core.App) *WebsiteConfig {
	if app == nil {
		return defaultWebsiteConfig()
	}
	if cfg, ok := app.GetItem[*WebsiteConfig]("config", "website"); ok && cfg != nil {
		return cfg
	}
	return defaultWebsiteConfig()
}

// ResolvedAssetsDir returns AssetsDir, or "{NewPageRootDir}/assets" / "assets" when blank.
func (c WebsiteConfig) ResolvedAssetsDir() string {
	assets := strings.TrimSpace(c.AssetsDir)
	if assets != "" {
		return assets
	}
	root := strings.Trim(strings.TrimSpace(c.NewPageRootDir), "/")
	if root == "" {
		return "assets"
	}
	return root + "/assets"
}

// NewPageRootSegments splits NewPageRootDir into trimmed non-empty path segments.
func (c WebsiteConfig) NewPageRootSegments() []string {
	return splitSlashSegments(c.NewPageRootDir)
}

// AssetsDirSegments splits ResolvedAssetsDir into trimmed non-empty path segments.
func (c WebsiteConfig) AssetsDirSegments() []string {
	return splitSlashSegments(c.ResolvedAssetsDir())
}

func splitSlashSegments(raw string) []string {
	trimmed := strings.Trim(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return nil
	}
	parts := strings.Split(trimmed, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
