package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr_leaves/lib"
)

func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
