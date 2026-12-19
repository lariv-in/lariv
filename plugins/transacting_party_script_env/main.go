// Command main exports the lariv.transacting_party_script_env dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/transacting_party_script_env/lib"
)

// GetPlugin returns the lariv.transacting_party_script_env plugin descriptor looked up by core/cmd.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
