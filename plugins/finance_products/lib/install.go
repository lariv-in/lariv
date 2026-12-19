package lib

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"maps"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func routeKey(app *core.App, name string) string {
	k, _ := httplib.Key(app, routeOwner, name)
	return k
}

// Install registers the finance_products model, migration, services, Accounting
// sidebar entry, preferences addon, dashboard addon tile, HTML fragments, and routes.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installModels(app)
	if err := installMigration(app); err != nil {
		return err
	}
	installServices(app)
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}
	app.SetItem(financeaccounts.SidebarItem{
		Key:         "products",
		Label:       "Products",
		Order:       60,
		Icon:        "box",
		RouteKey:    routeKey(app, nameList),
		MatchPrefix: []string{"/dashboard/finance-products"},
		External:    true,
	}, "finance_accounts", "sidebar_items", "products")

	app.SetItem(financeaccounts.PreferencesAddon{
		ID:     "finance-products",
		Title:  "Products",
		Order:  60,
		Render: renderPreferencesAddon,
		Save:   savePreferencesAddon,
		Read:   readPreferencesAddon,
		Apply:  applyPreferencesAddon,
	}, "finance_accounts", "preferences_addons", "finance-products")

	app.SetItem(dashboard.AppTile{
		Key:         "lariv.finance_products",
		VerboseName: "Finance products",
		Route:       routeKey(app, nameList),
		Icon:        "box",
		Type:        dashboard.PluginTypeAddon,
	}, "dashboard", "apps", "lariv.finance_products")
	return nil
}

// productTemplateSchema clones base and registers the built-in decimal variables
// available to product journal template formulas.
func productTemplateSchema(base formula.VariableSchema) formula.VariableSchema {
	s := maps.Clone(base)
	if s == nil {
		s = formula.VariableSchema{}
	}
	s["quantity"] = formula.VariableDef{Type: formula.TypeDecimal, AcceptedUnit: "None"}
	s["unit_rate"] = formula.VariableDef{Type: formula.TypeDecimal, AcceptedUnit: "None"}
	s["pre_tax"] = formula.VariableDef{Type: formula.TypeDecimal, AcceptedUnit: "None"}
	s["sales_price"] = formula.VariableDef{Type: formula.TypeDecimal, AcceptedUnit: "None"}
	return s
}

type preferenceTemplateItem struct {
	AccountID      int64  `json:"account_id"`
	AccountDisplay string `json:"account_display,omitempty"`
	Formula        string `json:"formula"`
}

// renderPreferencesAddon emits the default product journal and template line controls
// embedded inside the Accounting preferences form (singleton row id = 1).
func renderPreferencesAddon(ctx context.Context, app *core.App) (string, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return "", err
	}
	rows, err := pool.Query(ctx, `
		SELECT journal_id, account_id, formula
		FROM finance_products.product_preference_journal_items
		WHERE product_preferences_id = 1 ORDER BY id`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var jid int64
	var lines []financecommon.TemplateLineSpec
	var acctIDs []int64
	for rows.Next() {
		var j int64
		var l financecommon.TemplateLineSpec
		if err := rows.Scan(&j, &l.AccountID, &l.Formula); err != nil {
			return "", err
		}
		if jid == 0 {
			jid = j
		}
		lines = append(lines, l)
		if l.AccountID > 0 {
			acctIDs = append(acctIDs, l.AccountID)
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}

	journalDisplay := ""
	if jid > 0 {
		if fn, ok := app.GetItem[financeaccounts.JournalLabelsFunc]("finance_accounts", "services", "journal_labels"); ok && fn != nil {
			if jm, err := fn(ctx, []int64{jid}); err == nil {
				journalDisplay = jm[jid]
			}
		}
	}
	acctLabels := map[int64]string{}
	if len(acctIDs) > 0 {
		if fn, ok := app.GetItem[financeaccounts.AccountLabelsFunc]("finance_accounts", "services", "account_labels"); ok && fn != nil {
			if am, err := fn(ctx, acctIDs); err == nil {
				acctLabels = am
			}
		}
	}

	items := make([]preferenceTemplateItem, 0, len(lines))
	for _, l := range lines {
		items = append(items, preferenceTemplateItem{
			AccountID:      l.AccountID,
			AccountDisplay: acctLabels[l.AccountID],
			Formula:        l.Formula,
		})
	}
	b, _ := json.Marshal(items)
	if len(items) == 0 {
		b = []byte("[]")
	}
	jidStr := ""
	if jid > 0 {
		jidStr = formatID(jid)
	}
	return fmt.Sprintf(
		`<lariv-input-foreign-key id="product_pref_journal" name="product_pref_journal_id" label="Default Product Journal" value="%s" display="%s" href="/dashboard/finance/journals/select?for=product_pref_journal" placeholder="Select journal…"></lariv-input-foreign-key>`+
			`<lariv-input-journal-template id="product_pref_lines" name="product_pref_lines" label="Default Product Journal Template" account-href="/dashboard/finance/accounts/select?leaf=1" formula-placeholder="e.g. pre_tax or -pre_tax" items="%s"></lariv-input-journal-template>`,
		html.EscapeString(jidStr), html.EscapeString(journalDisplay), html.EscapeString(string(b)),
	), nil
}

func loadProductPrefTemplate(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}) (int64, []financecommon.TemplateLineSpec, error) {
	rows, err := q.Query(ctx, `
		SELECT journal_id, account_id, formula
		FROM finance_products.product_preference_journal_items
		WHERE product_preferences_id = 1 ORDER BY id`)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	var jid int64
	var lines []financecommon.TemplateLineSpec
	for rows.Next() {
		var j int64
		var l financecommon.TemplateLineSpec
		if err := rows.Scan(&j, &l.AccountID, &l.Formula); err != nil {
			return 0, nil, err
		}
		if jid == 0 {
			jid = j
		}
		lines = append(lines, l)
	}
	return jid, lines, rows.Err()
}

func saveProductPrefTemplate(ctx context.Context, tx pgx.Tx, jid int64, lines []financecommon.TemplateLineSpec) error {
	if jid == 0 && len(lines) == 0 {
		_, err := tx.Exec(ctx, `DELETE FROM finance_products.product_preference_journal_items WHERE product_preferences_id = 1`)
		return err
	}
	if jid <= 0 {
		return errors.New("product preferences: default journal is required when template lines are set")
	}
	if err := financecommon.ValidateTemplateLines(lines, productTemplateSchema(nil)); err != nil {
		return fmt.Errorf("product preferences: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM finance_products.product_preference_journal_items WHERE product_preferences_id = 1`); err != nil {
		return err
	}
	for _, l := range lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO finance_products.product_preference_journal_items (created_at, updated_at, product_preferences_id, journal_id, account_id, formula)
			VALUES (now(), now(), 1, $1, $2, $3)`, jid, l.AccountID, l.Formula); err != nil {
			return err
		}
	}
	return nil
}

func readPreferencesAddon(ctx context.Context, app *core.App) (map[string]any, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return nil, err
	}
	jid, lines, err := loadProductPrefTemplate(ctx, pool)
	if err != nil {
		return nil, err
	}
	var jidVal any
	if jid > 0 {
		jidVal = jid
	}
	return map[string]any{
		"product_pref_journal_id": jidVal,
		"product_pref_lines":      financecommon.PrefTemplateLinesToAny(lines),
	}, nil
}

func applyPreferencesAddon(ctx context.Context, tx pgx.Tx, values map[string]any) error {
	hasJID, jidPtr, err := financecommon.PrefOptPositiveInt64(values, "product_pref_journal_id")
	if err != nil {
		return err
	}
	rawLines, hasLines := values["product_pref_lines"]
	if !hasJID && !hasLines {
		return nil
	}
	curJID, curLines, err := loadProductPrefTemplate(ctx, tx)
	if err != nil {
		return err
	}
	if hasJID {
		if jidPtr == nil {
			curJID = 0
		} else {
			curJID = *jidPtr
		}
	}
	if hasLines {
		parsed, err := financecommon.PrefParseTemplateLines(rawLines)
		if err != nil {
			return fmt.Errorf("product preferences: %w", err)
		}
		curLines = parsed
	}
	return saveProductPrefTemplate(ctx, tx, curJID, curLines)
}

// savePreferencesAddon replaces the default product template lines inside the caller's
// transaction. Clearing both the journal and lines deletes all defaults.
func savePreferencesAddon(ctx context.Context, tx pgx.Tx, r *http.Request) error {
	vals := requestValues(r)
	jid := parsePositiveInt64(vals.Get("product_pref_journal_id"))
	lines, err := financecommon.ParseTemplateLines(vals.Get("product_pref_lines"))
	if err != nil {
		return fmt.Errorf("product preferences: %w", err)
	}
	return saveProductPrefTemplate(ctx, tx, jid, lines)
}

func collectAccountingSidebar(app *core.App) []financeaccounts.SidebarItem {
	m, ok := app.GetItem[*map[string]any]("finance_accounts", "sidebar_items")
	if !ok || m == nil {
		return nil
	}
	items := make([]financeaccounts.SidebarItem, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(financeaccounts.SidebarItem); ok {
			items = append(items, item)
		}
	}
	slices.SortFunc(items, func(a, b financeaccounts.SidebarItem) int {
		if a.External != b.External {
			if !a.External {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.Label, b.Label), cmp.Compare(a.Key, b.Key))
	})
	return items
}
