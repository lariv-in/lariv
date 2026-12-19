// Command main exports the lariv.contacts dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/contacts/lib"
)

// GetPlugin returns the lariv.contacts plugin definition exported to the dynamic loader.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
