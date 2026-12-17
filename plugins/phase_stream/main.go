package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/phase_stream/lib"
)

func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
