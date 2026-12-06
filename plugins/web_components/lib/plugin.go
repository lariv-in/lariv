package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

var (
	ProvideWebComponentsPhaseMeta = core.PhaseMeta{
		Name:        "lariv.web_components.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("1f538ced-2f90-4a63-a319-2fb66b427480"),
		Url:         "https://github.com/lariv-in/lariv/plugins/web_components",
	}
	RegisterWebComponentsRoutePhaseMeta = core.PhaseMeta{
		Name:        "lariv.web_components.register_route",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("f950e033-6a76-45d5-a6f8-bb346e3d9852"),
		Url:         "https://github.com/lariv-in/lariv/plugins/web_components",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.web_components",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"),
		Url:             "https://github.com/lariv-in/lariv/plugins/web_components",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.html_template",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:             "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:            "lariv.http_server",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"),
				Url:             "https://github.com/lariv-in/lariv/plugins/http_server",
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
		},
	}
}
