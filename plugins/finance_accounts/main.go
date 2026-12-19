// Command main exports the lariv.finance_accounts dynamic plugin (.so) for core/cmd.
package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_accounts/lib"
)

// GetPlugin returns the lariv.finance_accounts plugin descriptor for dynamic loading.
func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
