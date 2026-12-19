// Command main exports the lariv.hr_id_cards dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/hr_id_cards/lib"
)

// GetPlugin returns the lariv.hr_id_cards plugin descriptor for dynamic loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
