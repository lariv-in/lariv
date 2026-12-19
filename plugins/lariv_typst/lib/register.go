package lib

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// RegisterTypstRoutePhase mounts GET /typst/{file...}, registers the plugin config slot,
// and hooks font loading into http_server's serve startup (after config.toml is parsed).
type RegisterTypstRoutePhase struct{}

// Begin initializes config.lariv_typst if absent, mounts GET /typst/{file...},
// and registers loadConfiguredFontsOnApp with http_server's serve-startup hooks.
func (RegisterTypstRoutePhase) Begin(app *core.App) error {
	if _, ok := app.GetItem[*Config]("config", configNamespace); !ok {
		app.SetItem(&Config{}, "config", configNamespace)
	}
	if err := RegisterRoutes(app); err != nil {
		return err
	}
	httplib.RegisterServeStartup(app, loadConfiguredFontsOnApp)
	return nil
}

// End is a no-op because the route, config slot, and startup hook persist.
func (RegisterTypstRoutePhase) End(app *core.App) error {
	return nil
}

// loadConfiguredFontsOnApp runs after config.toml is parsed, merges any configured fonts
// into the per-app asset store, and replaces reg[Tag] directly because webcomponents.Register
// rejects duplicate tags.
func loadConfiguredFontsOnApp(app *core.App) error {
	cfg, ok := app.GetItem[*Config]("config", configNamespace)
	if !ok || cfg == nil || len(cfg.Fonts) == 0 {
		return nil
	}
	extra, err := LoadConfiguredFonts(context.Background(), cfg.Fonts)
	if err != nil {
		return err
	}
	if len(extra) == 0 {
		return nil
	}
	store, err := ensureAppAssets(app)
	if err != nil {
		return err
	}
	store.mergeFonts(extra)

	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return err
	}
	source, err := ComponentSource(app)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(source))
	reg[Tag] = webcomponents.Component{
		Tag:     Tag,
		Source:  source,
		Version: hex.EncodeToString(sum[:]),
	}
	return nil
}
