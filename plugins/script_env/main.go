package main

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.script_env",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"),
		Url:             "https://github.com/lariv-in/lariv/plugins/script_env",
		Register:        []core.Phase{RegisterPhase{}},
	}
}
