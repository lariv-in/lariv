package lib

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_accounts/lib/fragments"
)

func preferencesPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	view, err := buildPreferencesView(app, r, "", r.URL.Query().Get("saved") == "1")
	if err != nil {
		internalError(w, "preferencesPage", err)
		return
	}
	renderPage(app, w, r, fragments.Page{
		Title:   "Accounting Preferences",
		Crumbs:  []fragments.Crumb{{Label: "Accounting", Href: routePath(app, nameAccountsList)}, {Label: "Preferences"}},
		Sidebar: accountingSidebar(app, "preferences"),
		Main:    fragments.PreferencesForm(view),
	})
}

func preferencesSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFromBus(app)
	if err != nil {
		internalError(w, "preferencesSubmit pool", err)
		return
	}
	vals := requestValues(r)
	curID := parsePositiveInt64(vals.Get("default_currency_id"))
	addons := collectPreferencesAddons(app)

	_, err = withTx(r.Context(), pool, func(tx pgx.Tx) (struct{}, error) {
		var curArg any
		if curID > 0 {
			curArg = curID
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO finance_accounts.accounting_preferences (id, created_at, updated_at, default_currency_id)
			VALUES (1, now(), now(), $1)
			ON CONFLICT (id) DO UPDATE SET updated_at = now(), default_currency_id = EXCLUDED.default_currency_id`, curArg); err != nil {
			return struct{}{}, err
		}
		for _, addon := range addons {
			if addon.Save != nil {
				if err := addon.Save(r.Context(), tx, r); err != nil {
					return struct{}{}, err
				}
			}
		}
		return struct{}{}, nil
	})
	if err != nil {
		view, viewErr := buildPreferencesView(app, r, err.Error(), false)
		if viewErr != nil {
			internalError(w, "preferencesSubmit view", viewErr)
			return
		}
		renderFormError(app, w, r, fragments.Page{
			Title:   "Accounting Preferences",
			Sidebar: accountingSidebar(app, "preferences"),
			Main:    fragments.PreferencesForm(view),
		})
		return
	}
	http.Redirect(w, r, routePath(app, namePreferences)+"?saved=1", http.StatusSeeOther)
}

func buildPreferencesView(app *core.App, r *http.Request, errMsg string, saved bool) (fragments.PreferencesView, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return fragments.PreferencesView{}, err
	}
	var curID *int64
	var curName string
	err = pool.QueryRow(r.Context(), `
		SELECT p.default_currency_id, COALESCE(c.name, '')
		FROM finance_accounts.accounting_preferences p
		LEFT JOIN finance_accounts.currencies c ON c.id = p.default_currency_id
		WHERE p.id = 1`).Scan(&curID, &curName)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fragments.PreferencesView{}, err
	}
	var curIDStr string
	if curID != nil {
		curIDStr = formatID(*curID)
	}
	addons := collectPreferencesAddons(app)
	sections := make([]fragments.PreferencesAddonSection, 0, len(addons))
	for _, addon := range addons {
		if addon.Render == nil {
			continue
		}
		html, err := addon.Render(r.Context(), app)
		if err != nil {
			return fragments.PreferencesView{}, err
		}
		sections = append(sections, fragments.PreferencesAddonSection{
			ID:    addon.ID,
			Title: addon.Title,
			HTML:  html,
		})
	}
	return fragments.PreferencesView{
		Title:           "Accounting Preferences",
		Action:          routePath(app, namePreferencesSubmit),
		Error:           errMsg,
		Saved:           saved,
		CurrencyID:      curIDStr,
		CurrencyDisplay: curName,
		CurrencyPicker:  routePath(app, nameCurrencySelect) + "?for=default_currency",
		Addons:          sections,
	}, nil
}
