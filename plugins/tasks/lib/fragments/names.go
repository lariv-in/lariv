// Package fragments provides templ HTML components, layout shells, view structs,
// and fragment-name constants for the lariv.tasks plugin.
package fragments

// Registered HTML fragment names for the tasks plugin.
const (
	// FragDocument renders the full HTML page shell including head nodes and topbar.
	FragDocument = "lariv.tasks.document"
	// FragNav renders the sidebar, breadcrumbs, and main content area for navigation swaps.
	FragNav = "lariv.tasks.nav"
	// FragBody renders the main content component, optionally wrapped in a modal dialog.
	FragBody = "lariv.tasks.body"
	// FragPushHead renders the inline Web Push subscription script injected into the page head.
	FragPushHead = "lariv.tasks.push_head"
)
