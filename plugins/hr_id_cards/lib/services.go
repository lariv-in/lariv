package lib

import (
	"context"
	"strings"

	"github.com/lariv-in/lariv/core"
)

func installServices(app *core.App) {
	set := func(name string, fn any) { app.SetItem(fn, routeOwner, "services", name) }

	set("get_preferences", GetPreferencesFunc(func(ctx context.Context) (TemplatePreferences, error) {
		pool, err := poolOf(app)
		if err != nil {
			return TemplatePreferences{}, err
		}
		prefs, err := LoadPreferences(ctx, pool)
		if err != nil {
			return TemplatePreferences{}, err
		}
		return TemplatePreferences{
			CardTemplate:   prefs.CardTemplate,
			LayoutTemplate: prefs.LayoutTemplate,
		}, nil
	}))

	set("update_preferences", UpdatePreferencesFunc(func(ctx context.Context, p TemplatePreferences) (TemplatePreferences, error) {
		pool, err := poolOf(app)
		if err != nil {
			return TemplatePreferences{}, err
		}
		nullable := func(s string) *string {
			trimmed := strings.TrimSpace(s)
			if trimmed == "" {
				return nil
			}
			return &trimmed
		}
		_, err = pool.Exec(ctx, `
			INSERT INTO hr_id_cards.hr_id_card_preferences (id, created_at, updated_at, card_template, layout_template)
			VALUES (1, now(), now(), $1, $2)
			ON CONFLICT (id) DO UPDATE SET
				card_template = EXCLUDED.card_template,
				layout_template = EXCLUDED.layout_template,
				updated_at = now()
		`, nullable(p.CardTemplate), nullable(p.LayoutTemplate))
		if err != nil {
			return TemplatePreferences{}, err
		}
		return TemplatePreferences{
			CardTemplate:   strings.TrimSpace(p.CardTemplate),
			LayoutTemplate: strings.TrimSpace(p.LayoutTemplate),
		}, nil
	}))
}
