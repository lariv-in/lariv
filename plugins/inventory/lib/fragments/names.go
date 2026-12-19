// Package fragments defines the named HTML fragments, view models, and templ
// components rendered by lariv.inventory.
package fragments

// HTML fragment names registered with lariv.http_server.
const (
	// FragDocument renders the full HTML page shell with topbar, sidebar, and main content.
	FragDocument = "lariv.inventory.document"
	// FragNav renders the sidebar/breadcrumb/main layout for partial navigation requests.
	FragNav = "lariv.inventory.nav"
	// FragBody renders only the main view (optionally wrapped in lariv-modal for GET partials).
	FragBody = "lariv.inventory.body"
)
