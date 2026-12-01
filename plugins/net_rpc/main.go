package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/net_rpc/lib"
)

func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
