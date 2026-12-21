// Package lib implements the lariv.mdbook_builder pure-Go book builder library plugin.
// It compiles a book.toml + src/SUMMARY.md Markdown tree into static HTML, CSS, JS,
// and a client-side search index without shelling out to an external mdbook binary.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

// GetPlugin returns the plugin metadata for lariv.mdbook_builder.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.mdbook_builder",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("66b16c4c-f766-4b26-878e-262598397a4c"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_mdbook",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.markdown",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("478366aa-2a57-4073-9c73-2251e6ed8be9"),
				Url:         "https://github.com/lariv-in/lariv/plugins/lariv_markdown",
			},
		},
	}
}
