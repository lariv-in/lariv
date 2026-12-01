package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/logging/lib"
)

func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
