// Package lib provides shared utilities for the Lariv Finance Suite, including
// Indian fiscal-year calculations, environment-cookie parsing, HTTP QUERY/form
// and timezone helpers, Lucene query wrappers, document number templates,
// JSONB key-value references, sorting/pagination helpers, tax total formulas,
// journal template evaluation/preview helpers, and the shared Typst PDF
// template engine with Jinja-compatibility helpers.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

// GetPlugin returns the plugin descriptor for lariv.finance_common.
// The plugin exposes no Provide/Register lifecycle phases; sibling finance
// plugins import this package directly.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.finance_common",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("ee01dd85-c7c4-4c79-b5a7-f9ad95c15ad9"),
		Url:         "https://github.com/lariv-in/lariv/plugins/finance_common",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.formula",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("77541b17-aa69-46ac-9b37-58c00ad6857b"),
				Url:         "https://github.com/lariv-in/lariv/plugins/lariv_formula",
			},
		},
	}
}
