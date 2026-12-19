// Package lib implements the lariv.milkdown plugin. It embeds and serves the
// Milkdown and Milkdown Crepe rich-text Markdown editor custom elements
// (<lariv-milkdown> and <lariv-milkdown-crepe>) along with their shadow-DOM
// stylesheets under GET /milkdown/{file...}.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// RegisterMilkdownRoutePhaseMeta identifies the phase that mounts the CSS asset route.
	RegisterMilkdownRoutePhaseMeta = core.PhaseMeta{
		Name:        "lariv.milkdown.register_route",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8d2436bb-b46b-4cff-bbf7-18cbd75db767"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_milkdown",
	}
	// RegisterMilkdownComponentPhaseMeta identifies the phase that registers both custom elements.
	RegisterMilkdownComponentPhaseMeta = core.PhaseMeta{
		Name:        "lariv.milkdown.register_component",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("1805557d-6ac0-451a-aefd-a550c88c0da1"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_milkdown",
	}
)

// GetPlugin returns the lariv.milkdown plugin definition and its Register phases.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.milkdown",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("c63aabad-1581-46fa-8e4e-c484b49c9bf1"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_milkdown",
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
				PhaseInterface: RegisterMilkdownRoutePhase{},
				PhaseMeta:      RegisterMilkdownRoutePhaseMeta,
				Dependencies: []core.PhaseMeta{
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
				},
			},
			{
				PhaseInterface: RegisterMilkdownComponentPhase{},
				PhaseMeta:      RegisterMilkdownComponentPhaseMeta,
				Dependencies: []core.PhaseMeta{
					RegisterMilkdownRoutePhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
				},
			},
		},
	}
}
