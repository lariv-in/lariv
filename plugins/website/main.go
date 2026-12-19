// Command main exports the lariv.website dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/website/lib"
)

// GetPlugin returns the lariv.website plugin descriptor for dynamic loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
