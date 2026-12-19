// Package fragments defines the view types, context helpers, and templ HTML
// fragments rendered by lariv.llm_assistant.
package fragments

// Registered HTML fragment names for full document, sidebar nav, and partial body responses.
const (
	FragDocument = "lariv.llm_assistant.document"
	FragNav      = "lariv.llm_assistant.nav"
	FragBody     = "lariv.llm_assistant.body"
)
