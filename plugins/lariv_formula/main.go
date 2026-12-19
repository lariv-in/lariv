// Command main exports the lariv.formula dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// GetPlugin returns the lariv.formula plugin definition for dynamic loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
