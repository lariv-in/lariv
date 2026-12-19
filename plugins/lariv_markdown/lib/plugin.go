// Package lib implements the lariv.markdown library plugin, providing safe
// Markdown-to-HTML rendering with gomarkdown and an x/net/html allowlist sanitizer.
// It defines no lifecycle phases and reads or writes no bus keys.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
)

// GetPlugin returns the plugin metadata for lariv.markdown.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.markdown",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("478366aa-2a57-4073-9c73-2251e6ed8be9"),
		Url:         "https://github.com/lariv-in/lariv/plugins/lariv_markdown",
	}
}
