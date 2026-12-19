package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// ProvideGrapeJSPhaseMeta identifies the phase that seeds the grapejs.* bus registries
	// with the built-in blocks, components, traits, and themes.
	ProvideGrapeJSPhaseMeta = core.PhaseMeta{
		Name:        "lariv.grapejs.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("00344d41-7a52-464b-ad15-9d4f211ab5e3"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_grapejs",
	}
	// RegisterGrapeJSRoutePhaseMeta identifies the phase that mounts GET /grapejs/{file...}.
	RegisterGrapeJSRoutePhaseMeta = core.PhaseMeta{
		Name:        "lariv.grapejs.register_route",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("9e4f7ae3-2e4d-400e-ae7c-aa42a1de1104"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_grapejs",
	}
	// RegisterGrapeJSComponentPhaseMeta identifies the phase that registers <lariv-grapejs>.
	RegisterGrapeJSComponentPhaseMeta = core.PhaseMeta{
		Name:        "lariv.grapejs.register_component",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("ddf6584a-9246-4740-bdff-4570efd46887"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_grapejs",
	}
)

// GetPlugin returns the lariv.grapejs plugin definition and its Provide/Register phases.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.grapejs",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("c845cd35-9e6c-4dcd-8569-1cf1f0730495"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_grapejs",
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
		Provide: []core.Phase{
			{
				PhaseInterface: ProvideGrapeJSPhase{},
				PhaseMeta:      ProvideGrapeJSPhaseMeta,
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterGrapeJSRoutePhase{},
				PhaseMeta:      RegisterGrapeJSRoutePhaseMeta,
				Dependencies: []core.PhaseMeta{
					ProvideGrapeJSPhaseMeta,
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
				},
			},
			{
				PhaseInterface: RegisterGrapeJSComponentPhase{},
				PhaseMeta:      RegisterGrapeJSComponentPhaseMeta,
				Dependencies: []core.PhaseMeta{
					ProvideGrapeJSPhaseMeta,
					RegisterGrapeJSRoutePhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
				},
			},
		},
	}
}
