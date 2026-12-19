// Command main exports the lariv.jsondiff dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/lariv_jsondiff/lib"
)

// GetPlugin returns the lariv.jsondiff plugin definition for dynamic loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
