// Package fragments defines the templ views, view-model types, and HTML fragment
// names rendered by the lariv.filesystem plugin.
package fragments

// Fragment names registered on the html_frags registry so other plugins can
// reference them by name.
const (
	FragDocument = "lariv.filesystem.document"
	FragNav      = "lariv.filesystem.nav"
	FragBody     = "lariv.filesystem.body"
)
