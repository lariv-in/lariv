package main

import (
	"runtime"

	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.config",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Url:             "https://github.com/lariv-in/lariv/plugins/config",
		Provide:         []core.Phase{ProvideConfigPhase{}},
		Run:             []core.Phase{ParseConfigPhase{}},
	}
}
