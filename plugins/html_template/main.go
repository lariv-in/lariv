package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/html_template/lib"
)

func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
