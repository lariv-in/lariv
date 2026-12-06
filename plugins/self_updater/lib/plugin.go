package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	configlib "github.com/lariv-in/lariv/plugins/config/lib"
	httpserverlib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

var (
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.self_updater.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("128de799-5452-41a6-8de0-4de820c33e0b"),
		Url:         "https://github.com/lariv-in/lariv/plugins/self_updater",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.self_updater",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("ce521d5a-f94b-4b00-9104-4d473ef45db9"),
		Url:             "https://github.com/lariv-in/lariv/plugins/self_updater",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.config",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("8f8349e5-1d0e-4265-86b9-1ae4db49919d"),
				Url:             "https://github.com/lariv-in/lariv/plugins/config",
			},
			{
				Name:            "lariv.http_server",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("13d02b15-5b90-45f4-9530-8531cd408486"),
				Url:             "https://github.com/lariv-in/lariv/plugins/http_server",
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					configlib.ProvideConfigPhaseMeta,
					httpserverlib.ProvideRoutesPhaseMeta,
					httpserverlib.ProvideHTMLFragsPhaseMeta,
				},
			},
		},
	}
}
