// Package fragments defines the templ components, view models, and HTML fragment
// identifiers used to render lariv.documents pages, partials, modals, and sidebars.
package fragments

// HTML fragment names registered by lariv.documents in http_server's fragment registry.
const (
	// FragDocument renders the full page shell (Shell).
	FragDocument = "lariv.documents.document"
	// FragNav renders navigation chrome updates (Nav).
	FragNav = "lariv.documents.nav"
	// FragBody renders main body swaps for partial requests (Body).
	FragBody = "lariv.documents.body"
)
