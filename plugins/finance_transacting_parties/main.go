package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
)

func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
