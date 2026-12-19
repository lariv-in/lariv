package lib

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func routeKey(app *core.App, name string) string {
	k, _ := httplib.Key(app, routeOwner, name)
	return k
}

// Install wires the credit notes pgdb model, schema migration, bus services,
// HTML fragments, guarded HTTP routes, Accounting sidebar/preferences add-ons,
// deletion hook maps, source-doc handler, and dashboard add-on tile onto app.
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
		Key:         "credit-notes",
		Label:       "Credit notes",
		Order:       90,
		Icon:        "file-minus",
		RouteKey:    routeKey(app, nameList),
		MatchPrefix: []string{"/dashboard/finance-credit-notes"},
		External:    true,
	}, "finance_accounts", "sidebar_items", "credit-notes")

	app.SetItem(financeaccounts.PreferencesAddon{
		ID:     "finance-creditnotes",
		Title:  "Credit notes",
		Order:  90,
		Render: renderPreferencesAddon,
		Save:   savePreferencesAddon,
		Read:   readPreferencesAddon,
		Apply:  applyPreferencesAddon,
	}, "finance_accounts", "preferences_addons", "finance-creditnotes")

	app.SetItem(&map[string]any{}, busNamespace, "before_delete_hooks")
	app.SetItem(&map[string]any{}, busNamespace, "preview_delete_hooks")

	app.SetItem(financeaccounts.SourceDocHandler{
		Type:        CreditNoteSourceDocType,
		DisplayName: "Credit Note",
		DetailHref: func(a *core.App, id int64) string {
			return routePath(a, nameDetail, "id", strconv.FormatInt(id, 10))
		},
		LoadLabel: func(ctx context.Context, id int64) (string, error) {
			pool, err := poolFromBus(app)
			if err != nil {
				return "", err
			}
			var num string
			err = pool.QueryRow(ctx, `SELECT credit_note_number FROM finance_creditnotes.credit_notes WHERE id = $1`, id).Scan(&num)
			return num, err
		},
		GenerateJournalEntryItems: generateCreditNoteJournalEntryItems,
		DeleteSourceDoc: func(ctx context.Context, tx pgx.Tx, id int64) error {
			for _, hook := range collectBeforeDeleteHooks(app) {
				if err := hook(ctx, tx, id); err != nil {
					return err
				}
			}
			_, err := tx.Exec(ctx, `DELETE FROM finance_creditnotes.credit_notes WHERE id = $1`, id)
			return err
		},
		DependentDocs: func(ctx context.Context, id int64) ([]financeaccounts.DependentDoc, error) {
			var out []financeaccounts.DependentDoc
			for _, hook := range collectPreviewDeleteHooks(app) {
				deps, err := hook(ctx, id)
				if err != nil {
					return nil, err
				}
				out = append(out, deps...)
			}
			return out, nil
		},
	}, "finance_accounts", "source_docs", CreditNoteSourceDocType)

	app.SetItem(dashboard.AppTile{
		Key:         "lariv.finance_creditnotes",
		VerboseName: "Finance credit notes",
		Route:       routeKey(app, nameList),
		Icon:        "file-minus",
		Type:        dashboard.PluginTypeAddon,
	}, "dashboard", "apps", "lariv.finance_creditnotes")
	return nil
}

// renderPreferencesAddon renders the credit note number format input for Accounting Preferences,
// falling back to defaultCreditNoteNumFmt when the singleton preference row is missing or blank.
func renderPreferencesAddon(ctx context.Context, app *core.App) (string, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return "", err
	}
	var fmtStr string
	err = pool.QueryRow(ctx, `SELECT COALESCE(credit_note_number_format, '') FROM finance_creditnotes.credit_note_preferences WHERE id = 1`).Scan(&fmtStr)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if fmtStr == "" {
		fmtStr = defaultCreditNoteNumFmt
	}
	return fmt.Sprintf(
		`<lariv-input-text name="credit_note_number_format" label="Credit Note Number Format" value="%s"></lariv-input-text>`,
		html.EscapeString(fmtStr),
	), nil
}

// savePreferencesAddon validates and upserts the singleton credit_note_preferences row (id = 1).
func savePreferencesAddon(ctx context.Context, tx pgx.Tx, r *http.Request) error {
	_ = financecommon.ParseRequestForm(r)
	return saveCreditNotePreferences(ctx, tx, r.FormValue("credit_note_number_format"))
}

func readPreferencesAddon(ctx context.Context, app *core.App) (map[string]any, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return nil, err
	}
	var fmtStr string
	err = pool.QueryRow(ctx, `SELECT COALESCE(credit_note_number_format, '') FROM finance_creditnotes.credit_note_preferences WHERE id = 1`).Scan(&fmtStr)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if fmtStr == "" {
		fmtStr = defaultCreditNoteNumFmt
	}
	return map[string]any{
		"credit_note_number_format": fmtStr,
	}, nil
}

func applyPreferencesAddon(ctx context.Context, tx pgx.Tx, values map[string]any) error {
	present, fmtStr, err := financecommon.PrefOptString(values, "credit_note_number_format")
	if err != nil || !present {
		return err
	}
	return saveCreditNotePreferences(ctx, tx, fmtStr)
}

func saveCreditNotePreferences(ctx context.Context, tx pgx.Tx, fmtStr string) error {
	fmtStr = strings.TrimSpace(fmtStr)
	if fmtStr == "" {
		fmtStr = defaultCreditNoteNumFmt
	}
	if err := financecommon.ValidateNumberTemplate(fmtStr); err != nil {
		return fmt.Errorf("credit_note_number_format: %w", err)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO finance_creditnotes.credit_note_preferences (id, created_at, updated_at, credit_note_number_format)
		VALUES (1, now(), now(), $1)
		ON CONFLICT (id) DO UPDATE SET updated_at = now(), credit_note_number_format = EXCLUDED.credit_note_number_format`, fmtStr)
	return err
}

// collectAccountingSidebar returns Accounting sidebar entries sorted with built-in items
// before external add-on items, then by Order, Label, and Key.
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
