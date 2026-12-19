// Command main exports the lariv.companies dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/companies/lib"
)

// GetPlugin returns the lariv.companies plugin definition exported by the .so module.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
