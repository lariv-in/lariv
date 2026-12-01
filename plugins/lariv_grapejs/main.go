package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
)

func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
