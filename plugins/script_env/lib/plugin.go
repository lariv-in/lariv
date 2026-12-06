package lib

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

var (
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("dc4d82ee-3fd2-407d-ac6c-d19e07e5de3c"),
		Url:         "https://github.com/lariv-in/lariv/plugins/script_env",
	}
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.script_env",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"),
		Url:             "https://github.com/lariv-in/lariv/plugins/script_env",
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
			},
		},
	}
}
