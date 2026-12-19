// Command main exports the lariv.typst dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/lariv_typst/lib"
)

// GetPlugin returns the lariv.typst plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
