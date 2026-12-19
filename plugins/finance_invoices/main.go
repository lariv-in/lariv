// Command main exports the lariv.finance_invoices dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_invoices/lib"
)

// GetPlugin returns the lariv.finance_invoices plugin definition loaded by core/cmd.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
