// Command main exports the lariv.notifications dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/notifications/lib"
)

// GetPlugin returns the lariv.notifications plugin descriptor looked up by core/cmd.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
