// Command main exports the lariv.transacting_party dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/transacting_party/lib"
)

// GetPlugin returns the lariv.transacting_party plugin descriptor for dynamic loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
