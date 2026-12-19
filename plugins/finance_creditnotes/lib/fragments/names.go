// Package fragments defines the named HTML fragments, view models, and templ
// components rendered by lariv.finance_creditnotes.
package fragments

// HTML fragment names registered with lariv.http_server.
const (
	// FragDocument renders the full HTML page shell with topbar, sidebar, and main content.
	FragDocument = "lariv.finance_creditnotes.document"
	// FragNav renders the sidebar, breadcrumbs, and main layout for partial navigation requests.
	FragNav = "lariv.finance_creditnotes.nav"
	// FragBody renders only the main view for partial body requests.
	FragBody = "lariv.finance_creditnotes.body"
)
