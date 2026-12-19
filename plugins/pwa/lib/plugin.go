package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// ProvidePwaPhaseMeta identifies the Provide phase that seeds extension maps and registers lariv-pwa-install.
	ProvidePwaPhaseMeta = core.PhaseMeta{
		Name:        "lariv.pwa.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("5739f4da-0659-4898-bc67-92aaf27c58f0"),
		Url:         "https://github.com/lariv-in/lariv/plugins/pwa",
	}
	// RegisterPhaseMeta identifies the Register phase that installs routes, chrome, config defaults, and services.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.pwa.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("b235d807-5907-4565-ab16-2f357eb7d6db"),
		Url:         "https://github.com/lariv-in/lariv/plugins/pwa",
	}
)

// GetPlugin returns the lariv.pwa plugin metadata, dependencies, and lifecycle phases.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.pwa",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("50de425a-e9c2-4b19-8a8e-11c61474bf38"),
		Url:         "https://github.com/lariv-in/lariv/plugins/pwa",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:        "lariv.config",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("8f8349e5-1d0e-4265-86b9-1ae4db49919d"),
				Url:         "https://github.com/lariv-in/lariv/plugins/config",
			},
			{
				Name:        "lariv.http_server",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"),
				Url:         "https://github.com/lariv-in/lariv/plugins/http_server",
			},
			{
				Name:        "lariv.web_components",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"),
				Url:         "https://github.com/lariv-in/lariv/plugins/web_components",
			},
		},
		Provide: []core.Phase{
			{
				PhaseInterface: ProvidePwaPhase{},
				PhaseMeta:      ProvidePwaPhaseMeta,
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					ProvidePwaPhaseMeta,
					configlib.ProvideConfigPhaseMeta,
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
					webcomponentslib.RegisterWebComponentsRoutePhaseMeta,
				},
			},
		},
	}
}
