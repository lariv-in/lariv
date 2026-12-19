// Command main exports the lariv.finance_taxes dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_taxes/lib"
)

// GetPlugin returns the lariv.finance_taxes plugin descriptor exported for dynamic loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
