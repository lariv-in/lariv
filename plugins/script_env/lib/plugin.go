package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

var (
	// RegisterPhaseMeta identifies the phase that installs the registry and bus services.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("dc4d82ee-3fd2-407d-ac6c-d19e07e5de3c"),
		Url:         "https://github.com/lariv-in/lariv/plugins/script_env",
	}
)

// GetPlugin returns the core.Plugin definition for lariv.script_env.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"),
		Url:         "https://github.com/lariv-in/lariv/plugins/script_env",
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
			},
		},
	}
}
