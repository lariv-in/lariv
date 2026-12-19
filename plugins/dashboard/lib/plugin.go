package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponentslib "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var (
	// ProvideAppsPhaseMeta identifies the phase that seeds dashboard.apps on the bus.
	ProvideAppsPhaseMeta = core.PhaseMeta{
		Name:        "lariv.dashboard.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8022f71d-bf97-4d38-a53a-5c72c9b99020"),
		Url:         "https://github.com/lariv-in/lariv/plugins/dashboard",
	}
	// RegisterPhaseMeta identifies the phase that relocates users routes, mounts dashboard routes,
	// sets users.home, and registers the app grid web component and HTML fragments.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.dashboard.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("905fdb0d-3f9d-45e2-85c3-f8f3b5851d5f"),
		Url:         "https://github.com/lariv-in/lariv/plugins/dashboard",
	}
)

// GetPlugin returns the core.Plugin definition for lariv.dashboard.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.dashboard",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("cd33d91e-9170-4796-9cd0-7f71a9b6dd3e"),
		Url:         "https://github.com/lariv-in/lariv/plugins/dashboard",
		Dependencies: []core.PluginMeta{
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
			{
				Name:        "lariv.web_components",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"),
				Url:         "https://github.com/lariv-in/lariv/plugins/web_components",
			},
			{
				Name:        "lariv.users",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("7edd2810-b778-4441-84b1-d25c3b25ea47"),
				Url:         "https://github.com/lariv-in/lariv/plugins/users",
			},
		},
		Provide: []core.Phase{
			{
				PhaseInterface: ProvideAppsPhase{},
				PhaseMeta:      ProvideAppsPhaseMeta,
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					ProvideAppsPhaseMeta,
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
					webcomponentslib.ProvideWebComponentsPhaseMeta,
					{
						Name:        "lariv.users.register",
						Version:     "v0.0.1",
						Fingerprint: uuid.MustParse("22f0d38c-d4e7-4bdc-a506-8bfd0fd8534b"),
						Url:         "https://github.com/lariv-in/lariv/plugins/users",
					},
				},
			},
		},
	}
}
