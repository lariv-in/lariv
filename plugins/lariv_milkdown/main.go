// Command main exports the lariv.milkdown dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/lariv_milkdown/lib"
)

// GetPlugin returns the lariv.milkdown plugin definition.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
