package main

import (
	"runtime"

	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:            "lariv.markdown",
		Version:         "v0.0.1",
		CompilerVersion: runtime.Version(),
		Fingerprint:     uuid.MustParse("478366aa-2a57-4073-9c73-2251e6ed8be9"),
		Url:             "https://github.com/lariv-in/lariv/plugins/lariv_markdown",
	}
}
