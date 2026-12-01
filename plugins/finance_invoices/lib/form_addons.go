package lib

import (
	"context"
	"log"
	"net/url"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
)

// renderFormAddons renders every registered form addon section for draftID (0 on create).
// A section whose Render fails is logged and left out, so a broken addon cannot take the
// draft form down. It returns nil when no addon is registered.
func renderFormAddons(ctx context.Context, app *core.App, draftID int64) []templ.Component {
	addons := collectFormAddons(app)
	if len(addons) == 0 {
		return nil
	}
	out := make([]templ.Component, 0, len(addons))
	for _, a := range addons {
		if a.Render == nil {
			continue
		}
		c, err := a.Render(ctx, app, draftID)
		if err != nil {
			log.Printf("finance_invoices: form addon %q render: %v", a.Key, err)
			continue
		}
		if c != nil {
			out = append(out, c)
		}
	}
	return out
}

// formAddonSaveHook returns the hook that runs every addon Save, in (Order, Key) order, inside
// the draft's transaction, or nil when no addon has a Save.
func formAddonSaveHook(app *core.App, values url.Values) docTxHook {
	var saves []FormAddon
	for _, a := range collectFormAddons(app) {
		if a.Save != nil {
			saves = append(saves, a)
		}
	}
	if len(saves) == 0 {
		return nil
	}
	return func(ctx context.Context, tx pgx.Tx, draftID int64) error {
		for _, a := range saves {
			if err := a.Save(ctx, tx, draftID, values); err != nil {
				return err
			}
		}
		return nil
	}
}
