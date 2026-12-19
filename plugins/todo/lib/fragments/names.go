// Package fragments defines HTML fragment names, view models, and templ components for lariv.todo.
package fragments

// Fragment names registered on html_frags.
const (
	// FragDocument renders the full HTML document shell including topbar and sidebar.
	FragDocument = "lariv.todo.document"
	// FragNav renders the sidebar layout partial carrying data-lariv-title for navigation swaps.
	FragNav = "lariv.todo.nav"
	// FragBody renders the main body partial for QUERY and /partials/... swaps.
	FragBody = "lariv.todo.body"
)
