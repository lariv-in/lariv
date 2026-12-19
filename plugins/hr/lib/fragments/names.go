// Package fragments defines the HTML fragment keys, view models, and templ
// components used by the lariv.hr plugin.
package fragments

// Registered HTML fragment names in httplib's html_frags registry.
const (
	// FragDocument renders the full HTML document shell with topbar and sidebar.
	FragDocument = "lariv.hr.document"
	// FragNav renders the sidebar/breadcrumbs/main navigation fragment.
	FragNav = "lariv.hr.nav"
	// FragBody renders the main content body (wrapped in <lariv-modal> on GET partials).
	FragBody = "lariv.hr.body"
)
