// Command main exports the lariv.documents dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/documents/lib"
)

// GetPlugin returns the lariv.documents plugin definition for dynamic plugin loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
