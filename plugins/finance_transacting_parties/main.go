// Command main exports the lariv.finance_transacting_parties dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
)

// GetPlugin returns the lariv.finance_transacting_parties plugin descriptor exported for dynamic loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
