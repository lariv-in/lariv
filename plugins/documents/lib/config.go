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
// It is read from the bus key "config.documents"; Install seeds defaults when absent.
type Config struct {
	// LuaCacheTTL is a Go time.ParseDuration string controlling compiled Lua cache TTL.
	// Missing, invalid, or non-positive values fall back to 10m.
	LuaCacheTTL string `toml:"luaCacheTTL" json:"luaCacheTTL"`
	// LuaCacheMaxEntries bounds the compiled Lua cache size using LRU eviction.
	// Non-positive values fall back to 128.
	LuaCacheMaxEntries int `toml:"luaCacheMaxEntries" json:"luaCacheMaxEntries"`
}

// documentsLuaCacheSettings reads cache settings from config.documents and silently
// falls back to defaultLuaCacheTTL/defaultLuaCacheMaxEntries on missing or invalid values.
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
