// Package fragments contains HTML fragment names, templ components, and view structs
// for the lariv.finance_purchases web interface.
package fragments

const (
	// FragDocument is the full HTML shell fragment name.
	FragDocument = "lariv.finance_purchases.document"
	// FragNav is the navigation shell fragment name returned for SPA nav requests.
	FragNav = "lariv.finance_purchases.nav"
	// FragBody is the body content fragment name returned for partial requests (optionally modal-wrapped).
	FragBody = "lariv.finance_purchases.body"
)
