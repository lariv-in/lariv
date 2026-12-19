// Package lib implements the lariv.typst plugin. It embeds and serves the
// <lariv-typst> custom element, brotli-compressed Typst compiler/renderer WASM
// binaries, and 21 pinned fonts under GET /typst/{file...}, and optionally loads
// additional fonts configured under [lariv_typst] in config.toml at serve startup.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// RegisterTypstRoutePhaseMeta identifies the phase that registers the config slot,
	// mounts the asset route, and installs the serve-startup font loader hook.
	RegisterTypstRoutePhaseMeta = core.PhaseMeta{
		Name:        "lariv.typst.register_route",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("7c1a2867-3d89-4df4-ab23-b8f010e70c61"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_typst",
	}
	// RegisterTypstComponentPhaseMeta identifies the phase that registers <lariv-typst>.
	RegisterTypstComponentPhaseMeta = core.PhaseMeta{
		Name:        "lariv.typst.register_component",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("00b16a80-e7f9-43bc-afac-ff242bdca67a"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_typst",
	}
)

// GetPlugin returns the lariv.typst plugin definition and its Register phases.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.typst",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("577a6b92-f242-4cc7-a70f-76b7a5a428bf"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_typst",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.web_components",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"),
				Url:         "https://github.com/lariv-in/lariv/plugins/web_components",
			},
			{
				Name:        "lariv.http_server",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"),
				Url:         "https://github.com/lariv-in/lariv/plugins/http_server",
			},
		},
		// The route is registered before the component, which needs its key to build asset URLs.
		Register: []core.Phase{
			{
				PhaseInterface: RegisterTypstRoutePhase{},
				PhaseMeta:      RegisterTypstRoutePhaseMeta,
				Dependencies: []core.PhaseMeta{
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
				},
			},
			{
				PhaseInterface: RegisterTypstComponentPhase{},
				PhaseMeta:      RegisterTypstComponentPhaseMeta,
				Dependencies: []core.PhaseMeta{
					RegisterTypstRoutePhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
				},
			},
		},
	}
}
