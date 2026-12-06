package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

var ProvideJsonDiffPhaseMeta = core.PhaseMeta{
	Name:        "lariv.jsondiff.provide",
	Version:     "v0.0.1",
	Fingerprint: uuid.MustParse("1a38713e-d0e5-48d1-ac3e-3df1ac92ace0"),
	Url:         "https://github.com/lariv-in/lariv/plugins/lariv_jsondiff",
}

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.jsondiff",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("04dd6b41-1caa-48c6-b259-00931fdf5c0b"),
		Url:             "https://github.com/lariv-in/lariv/plugins/lariv_jsondiff",
		Dependencies: []core.PluginMeta{
			{
				Name:            "lariv.web_components",
				Version:         "v0.0.1",
				CompilerVersion: runtime.Version(),
				Fingerprint:     uuid.MustParse("d9e07f18-cbd7-4018-88a7-45b66b7ff49c"),
				Url:             "https://github.com/lariv-in/lariv/plugins/web_components",
			},
		},
		Provide: []core.Phase{
			{
				PhaseInterface: ProvideJsonDiffPhase{},
				PhaseMeta:      ProvideJsonDiffPhaseMeta,
			},
		},
	}
}
