// Package fragments defines the named HTML fragments, view models, and templ
// components rendered by lariv.finance_invoices_log.
package fragments

// HTML fragment names registered with lariv.http_server.
const (
	// FragDocument renders the full HTML page shell with topbar, sidebar, and main content.
	FragDocument = "lariv.finance_invoices_log.document"
	// FragNav renders the sidebar/breadcrumb/main layout for partial navigation requests.
	FragNav = "lariv.finance_invoices_log.nav"
	// FragBody renders only the main audit-log table content for partial requests.
	FragBody = "lariv.finance_invoices_log.body"
)
