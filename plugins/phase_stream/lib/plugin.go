package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

const (
	pluginName = "lariv.phase_stream"
	phaseName  = "lariv.phase_stream.provide"
)

var ProvideStreamPhaseMeta = core.PhaseMeta{
	Name:        phaseName,
	Version:     "v0.0.1",
	Fingerprint: uuid.MustParse("7a1c9e2b-5d4f-4b8a-8c3e-1f6d2b9a4e70"),
	Url:         "https://github.com/lariv-in/lariv/plugins/phase_stream",
}

func GetPlugin() core.Plugin {
	return core.Plugin{
		PluginMeta: core.PluginMeta{
			Name:            pluginName,
			Version:         "v0.0.1",
			CompilerVersion: runtime.Version(),
			Fingerprint:     uuid.MustParse("3e8b4c9a-1f2d-4a6e-9b3c-7d5f1e2a8c04"),
			Url:             "https://github.com/lariv-in/lariv/plugins/phase_stream",
		},
		Provide: []core.Phase{
			{
				PhaseInterface: ProvideStreamPhase{},
				PhaseMeta:      ProvideStreamPhaseMeta,
			},
		},
		PhaseHooks: []core.PhaseHook{
			streamPhaseHook,
		},
	}
}
