// Package fragments defines the HTML fragment names, view models, and templ
// components rendered by lariv.finance_accounts routes.
package fragments

const (
	// FragDocument is the full HTML document shell fragment name.
	FragDocument = "lariv.finance_accounts.document"
	// FragNav is the sidebar + breadcrumbs + main navigation swap fragment name.
	FragNav = "lariv.finance_accounts.nav"
	// FragBody is the partial content fragment name (optionally wrapped in <lariv-modal>).
	FragBody = "lariv.finance_accounts.body"
)
