// Command main exports the lariv.filesystem_sync dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
)

// GetPlugin returns the lariv.filesystem_sync plugin descriptor looked up by core/cmd.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
