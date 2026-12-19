// Package lib implements the lariv.formula library plugin, providing fixed-point
// 6-decimal arithmetic (Decimal), unit-aware variable schemas and measures, and
// expr-backed formula validation and evaluation. It defines no lifecycle phases
// and reads or writes no bus keys.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

// GetPlugin returns the plugin metadata for lariv.formula.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.formula",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("77541b17-aa69-46ac-9b37-58c00ad6857b"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_formula",
	}
}
