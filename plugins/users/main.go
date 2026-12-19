// Command main exports the lariv.users dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/users/lib"
)

// GetPlugin returns the lariv.users plugin definition for the Lariv runtime.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
