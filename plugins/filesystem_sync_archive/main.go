package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem_sync_archive/lib"
)

func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
