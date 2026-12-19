// Package fragments defines the named HTML fragments, view models, and templ
// components rendered by lariv.finance_payments.
package fragments

// HTML fragment names registered with lariv.http_server.
const (
	// FragDocument renders the full HTML page shell with topbar, sidebar, and main content.
	FragDocument = "lariv.finance_payments.document"
	// FragNav renders the sidebar, breadcrumbs, and main layout for partial navigation requests.
	FragNav = "lariv.finance_payments.nav"
	// FragBody renders only the main view, optionally wrapped in lariv-modal for GET partials.
	FragBody = "lariv.finance_payments.body"
)
