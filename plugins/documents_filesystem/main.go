package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/documents_filesystem/lib"
)

func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
