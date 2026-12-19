// Command main exports the lariv.finance_purchases dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_purchases/lib"
)

// GetPlugin returns the lariv.finance_purchases plugin definition for the dynamic loader.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
