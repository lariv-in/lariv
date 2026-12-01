package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/transacting_party_script_env/lib"
)

func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
