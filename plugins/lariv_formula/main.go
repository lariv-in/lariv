package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
