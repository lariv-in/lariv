package lib

import (
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
)

const (
	defaultLuaCacheTTL        = 10 * time.Minute
	defaultLuaCacheMaxEntries = 128
)

// Config holds configuration for the documents plugin under [documents] in config.toml.
type Config struct {
	LuaCacheTTL        string `toml:"luaCacheTTL" json:"luaCacheTTL"`
	LuaCacheMaxEntries int    `toml:"luaCacheMaxEntries" json:"luaCacheMaxEntries"`
}

func documentsLuaCacheSettings(app *core.App) (ttl time.Duration, maxEntries int) {
	ttl = defaultLuaCacheTTL
	maxEntries = defaultLuaCacheMaxEntries
	if app == nil {
		return ttl, maxEntries
	}
	cfg, ok := app.GetItem[*Config]("config", BusNamespace)
	if !ok || cfg == nil {
		return ttl, maxEntries
	}
	if raw := strings.TrimSpace(cfg.LuaCacheTTL); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			ttl = d
		}
	}
	if cfg.LuaCacheMaxEntries > 0 {
		maxEntries = cfg.LuaCacheMaxEntries
	}
	return ttl, maxEntries
}
