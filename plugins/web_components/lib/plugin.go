// Package lib is the lariv.web_components plugin. It embeds and serves Lariv's
// custom-element JavaScript modules, Tabler outline SVG icons, and MapLibre GL JS
// assets, injects document <head> data blocks and runtime scripts via Slot, and
// provides server-side helpers for topbar buttons, head nodes, table columns,
// pagination, foreign-key pickers, many-to-many selected-lines tables, and
// <lariv-chat> WebSocket backends.
//
// Bus keys read or written on *core.App:
//
//	web_components         *map[string]Component: component registry seeded in
//	                       ProvideWebComponentsPhase.Begin and deleted in End.
//	head_nodes             *map[string]HeadNode (HeadNodesKey): full-page <head>
//	                       fragment contributors; survives Provide End.
//	topbar_buttons         *map[string]TopbarButton (TopbarButtonsKey): topbar
//	                       fragment contributors; survives Provide End.
//	config.web_components  *Config: [web_components] TOML config registered in
//	                       RegisterConfigPhase.Begin (defaultCountry).
//	routes                 *map[string]core.AppGetter[httplib.Route]: mounted by
//	                       RegisterRoutes under owner "web_components" (routes
//	                       "component", "icon", and "maplibre").
//	html_fragments         read via httplib.FromApp when rendering head nodes
//	                       and topbar buttons.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

var (
	// ProvideWebComponentsPhaseMeta identifies the Provide phase that seeds the
	// component registry, head nodes, and topbar buttons, then registers embedded JS modules.
	ProvideWebComponentsPhaseMeta = core.PhaseMeta{
		Name:        "lariv.web_components.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("1f538ced-2f90-4a63-a319-2fb66b427480"),
		Url:         "https://github.com/lariv-in/lariv/plugins/web_components",
	}
	// RegisterWebComponentsRoutePhaseMeta identifies the Register phase that mounts
	// the component, icon, and MapLibre HTTP routes.
	RegisterWebComponentsRoutePhaseMeta = core.PhaseMeta{
		Name:        "lariv.web_components.register_route",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("f950e033-6a76-45d5-a6f8-bb346e3d9852"),
		Url:         "https://github.com/lariv-in/lariv/plugins/web_components",
	}
	// RegisterWebComponentsConfigPhaseMeta identifies the Register phase that attaches
	// the [web_components] config struct to ("config", "web_components").
	RegisterWebComponentsConfigPhaseMeta = core.PhaseMeta{
		Name:        "lariv.web_components.register_config",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("a2f39d6e-3e72-4f9b-8c1a-45e6a9c4b112"),
		Url:         "https://github.com/lariv-in/lariv/plugins/web_components",
	}
)

// GetPlugin returns the lariv.web_components plugin definition.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.web_components",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"),
		Url:         "https://github.com/lariv-in/lariv/plugins/web_components",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.config",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("8f8349e5-1d0e-4265-86b9-1ae4db49919d"),
				Url:         "https://github.com/lariv-in/lariv/plugins/config",
			},
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:        "lariv.http_server",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"),
				Url:         "https://github.com/lariv-in/lariv/plugins/http_server",
			},
		},
		Provide: []core.Phase{
			{
				PhaseInterface: ProvideWebComponentsPhase{},
				PhaseMeta:      ProvideWebComponentsPhaseMeta,
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterWebComponentsRoutePhase{},
				PhaseMeta:      RegisterWebComponentsRoutePhaseMeta,
				Dependencies: []core.PhaseMeta{
					ProvideWebComponentsPhaseMeta,
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
				},
			},
			{
				PhaseInterface: RegisterConfigPhase{},
				PhaseMeta:      RegisterWebComponentsConfigPhaseMeta,
				Dependencies:   []core.PhaseMeta{configlib.ProvideConfigPhaseMeta},
			},
		},
	}
}
