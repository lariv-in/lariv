package main

import (
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_invoices_log/lib"
)

func GetPlugin() core.Plugin {
	return lib.GetPlugin()
}
