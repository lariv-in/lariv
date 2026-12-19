// Command main exports the lariv.finance_products dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_products/lib"
)

// GetPlugin returns the lariv.finance_products plugin descriptor exported for dynamic loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
