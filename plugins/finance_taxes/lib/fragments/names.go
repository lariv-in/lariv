// Package fragments defines templ UI components, view models, and registered
// HTML fragment names for the lariv.finance_taxes plugin.
package fragments

const (
	// FragDocument renders the full HTML page shell with topbar, sidebar, breadcrumbs, and main content.
	FragDocument = "lariv.finance_taxes.document"
	// FragNav renders the sidebar navigation layout swap fragment.
	FragNav = "lariv.finance_taxes.nav"
	// FragBody renders the main content body (wrapped in <lariv-modal> for GET partial requests).
	FragBody = "lariv.finance_taxes.body"
)
