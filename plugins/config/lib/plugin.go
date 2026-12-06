package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

var (
	ProvideConfigPhaseMeta = core.PhaseMeta{
		Name:        "lariv.config.provide",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("08a6d90e-bf90-42b5-87d3-1cc440c8be16"),
		Url:         "https://github.com/lariv-in/lariv/plugins/config",
	}
	ParseConfigPhaseMeta = core.PhaseMeta{
		Name:        "lariv.config.parse",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("8644c0d8-b268-4963-8de0-99e414b68204"),
		Url:         "https://github.com/lariv-in/lariv/plugins/config",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.config",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("8f8349e5-1d0e-4265-86b9-1ae4db49919d"),
		Url:             "https://github.com/lariv-in/lariv/plugins/config",
		Provide: []core.Phase{
			{
				PhaseInterface: ProvideConfigPhase{},
				PhaseMeta:      ProvideConfigPhaseMeta,
			},
		},
		Run: []core.Phase{
			{
				PhaseInterface: ParseConfigPhase{},
				PhaseMeta:      ParseConfigPhaseMeta,
				Dependencies:   []core.PhaseMeta{ProvideConfigPhaseMeta},
			},
		},
	}
}
