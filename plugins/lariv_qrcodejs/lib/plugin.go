// Package lib implements the lariv.qrcodejs plugin, which embeds qrcodejs and
// registers the <lariv-qrcode> custom element in the web_components registry.
//
// Bus keys written:
//   - ("web_components") via webcomponents.Register: adds the "lariv-qrcode" entry.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs <lariv-qrcode>.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.qrcodejs.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8fda82c6-897f-45dd-baf4-8f3aac442f82"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_qrcodejs",
	}
)

// GetPlugin returns the plugin metadata, dependencies, and lifecycle phases for lariv.qrcodejs.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.qrcodejs",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8b3f2c1a-7d4e-4b9a-9c2d-1e6f5a4b3c2d"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_qrcodejs",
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
