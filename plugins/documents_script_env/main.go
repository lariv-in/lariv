package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/documents_script_env/lib"
)

func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
