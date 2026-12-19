// Command main exports the lariv.grapejs dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
)

// GetPlugin returns the lariv.grapejs plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
