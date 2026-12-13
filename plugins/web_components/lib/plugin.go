package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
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
	RegisterWebComponentsConfigPhaseMeta = core.PhaseMeta{
		Name:        "lariv.web_components.register_config",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("a2f39d6e-3e72-4f9b-8c1a-45e6a9c4b112"),
		Url:         "https://github.com/lariv-in/lariv/plugins/web_components",
	}
	ValidateWebComponentsConfigPhaseMeta = core.PhaseMeta{
		Name:        "lariv.web_components.validate_config",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("5c8d1f3a-9e04-4d82-a3b7-61e4b8c7d209"),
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
				Name:            "lariv.config",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("8f8349e5-1d0e-4265-86b9-1ae4db49919d"),
				Url:             "https://github.com/lariv-in/lariv/plugins/config",
			},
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
			{
				PhaseInterface: RegisterConfigPhase{},
				PhaseMeta:      RegisterWebComponentsConfigPhaseMeta,
				Dependencies:   []core.PhaseMeta{configlib.ProvideConfigPhaseMeta},
			},
		},
		Run: []core.Phase{
			{
				PhaseInterface: ValidateConfigPhase{},
				PhaseMeta:      ValidateWebComponentsConfigPhaseMeta,
				Dependencies: []core.PhaseMeta{
					RegisterWebComponentsConfigPhaseMeta,
					configlib.ParseConfigPhaseMeta,
				},
			},
		},
	}
}
