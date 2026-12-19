// Command main exports the lariv.finance_transaction_documents dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_transaction_documents/lib"
)

// GetPlugin returns the lariv.finance_transaction_documents plugin definition for the dynamic loader.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
