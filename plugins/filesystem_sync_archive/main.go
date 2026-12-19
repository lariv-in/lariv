// Command main exports the lariv.filesystem_sync_archive dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem_sync_archive/lib"
)

// GetPlugin returns the lariv.filesystem_sync_archive plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
