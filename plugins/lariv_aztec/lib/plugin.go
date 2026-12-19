// Package lib implements the lariv.aztec plugin, which embeds bwip-js and
// registers the <lariv-aztec> custom element in the web_components registry.
//
// Bus keys written:
//   - ("web_components") via webcomponents.Register: adds the "lariv-aztec" entry.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs <lariv-aztec>.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.aztec.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("3f7a9c12-4b81-4e6d-9a2e-7c5d1f8a3b4c"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_aztec",
	}
)

// GetPlugin returns the plugin metadata, dependencies, and lifecycle phases for lariv.aztec.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.aztec",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("a1c4e829-6d13-4f92-b571-2e9a4c6d8f01"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_aztec",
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
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					webcomponentslib.ProvideWebComponentsPhaseMeta,
					webcomponentslib.RegisterWebComponentsRoutePhaseMeta,
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
				},
			},
		},
	}
}
