package lib

import "context"

// TemplatePreferences is the non-secret template subset of
// hr_id_cards.hr_id_card_preferences. Signing keys and signature VNodes are
// intentionally excluded from bus services and script_env adapters.
type TemplatePreferences struct {
	CardTemplate   string
	LayoutTemplate string
}

// GetPreferencesFunc returns the current card and layout templates.
type GetPreferencesFunc = func(ctx context.Context) (TemplatePreferences, error)

// UpdatePreferencesFunc updates only card_template and layout_template,
// leaving signing_key and signature_vnode_id untouched.
type UpdatePreferencesFunc = func(ctx context.Context, p TemplatePreferences) (TemplatePreferences, error)
