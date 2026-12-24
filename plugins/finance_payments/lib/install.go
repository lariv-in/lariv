package lib

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	dashboard "github.com/lariv-in/lariv/plugins/dashboard/lib"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	"github.com/lariv-in/lariv/plugins/finance_payments/lib/fragments"
	financeparties "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func routeKey(app *core.App, name string) string {
	k, _ := httplib.Key(app, routeOwner, name)
	return k
}

// Install wires the payments schema migration, pgdb model, bus services, HTML fragments,
// guarded HTTP routes, Accounting sidebar/preferences add-ons, deletion hook maps,
// source-doc handler, transacting-party sidebar/journal extensions, and dashboard add-on tile.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	if err := installMigration(app); err != nil {
		return err
	}
	installModels(app)
	installServices(app)
	if err := installFragments(app); err != nil {
		return err
	}
	if err := installRoutes(app); err != nil {
		return err
	}

	app.SetItem(financeaccounts.SidebarItem{
		Key:         "payments",
		Label:       "Payments",
		Order:       120,
		Icon:        "cash",
		RouteKey:    routeKey(app, nameList),
		MatchPrefix: []string{"/dashboard/finance-payments"},
		External:    true,
	}, "finance_accounts", "sidebar_items", "payments")

	app.SetItem(financeaccounts.PreferencesAddon{
		ID:     "finance-payments",
		Title:  "Payments",
		Order:  120,
		Render: renderPreferencesAddon,
		Save:   savePreferencesAddon,
		Read:   readPreferencesAddon,
		Apply:  applyPreferencesAddon,
	}, "finance_accounts", "preferences_addons", "finance-payments")

	app.SetItem(&map[string]any{}, busNamespace, "before_delete_hooks")
	app.SetItem(&map[string]any{}, busNamespace, "preview_delete_hooks")

	app.SetItem(financeaccounts.SourceDocHandler{
		Type:        PaymentSourceDocType,
		DisplayName: "Payment",
		DetailHref: func(a *core.App, id int64) string {
			return routePath(a, nameDetail, "id", strconv.FormatInt(id, 10))
		},
		LoadLabel: func(ctx context.Context, id int64) (string, error) {
			pool, err := poolFromBus(app)
			if err != nil {
				return "", err
			}
			var num string
			err = pool.QueryRow(ctx, `SELECT number FROM finance_payments.payments WHERE id = $1`, id).Scan(&num)
			return num, err
		},
		GenerateJournalEntryItems: func(ctx context.Context, tx pgx.Tx, id int64) (financeaccounts.GeneratedJournalEntry, error) {
			return generatePaymentJournalEntryItems(ctx, app, tx, id)
		},
		DeleteSourceDoc: func(ctx context.Context, tx pgx.Tx, id int64) error {
			for _, hook := range collectBeforeDeleteHooks(app) {
				if err := hook(ctx, tx, id); err != nil {
					return err
				}
			}
			_, err := tx.Exec(ctx, `DELETE FROM finance_payments.payments WHERE id = $1`, id)
			return err
		},
		DependentDocs: func(ctx context.Context, id int64) ([]financeaccounts.DependentDoc, error) {
			var out []financeaccounts.DependentDoc
			pool, err := poolFromBus(app)
			if err != nil {
				return nil, err
			}
			rows, err := pool.Query(ctx, `
				SELECT t.id, t.name
				FROM finance_payments.payment_taxes pt
				JOIN finance_taxes.taxes t ON t.id = pt.tax_id
				WHERE pt.payment_id = $1
				ORDER BY t.id ASC`, id)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			for rows.Next() {
				var taxID int64
				var taxName string
				if err := rows.Scan(&taxID, &taxName); err != nil {
					return nil, err
				}
				out = append(out, financeaccounts.DependentDoc{
					Label: "Payment Tax Link (will be deleted)",
					Value: fmt.Sprintf("%s (#%d)", taxName, taxID),
				})
			}
			if err := rows.Err(); err != nil {
				return nil, err
			}
			for _, hook := range collectPreviewDeleteHooks(app) {
				deps, err := hook(ctx, id)
				if err != nil {
					return nil, err
				}
				out = append(out, deps...)
			}
			return out, nil
		},
	}, "finance_accounts", "source_docs", PaymentSourceDocType)

	app.SetItem(financeparties.TransactingPartySidebarLink{
		Key:   "payments",
		Title: "Payments",
		Order: 80,
		Href: func(a *core.App, customerID int64) string {
			return routePath(a, nameTransactingPartyPayments, "id", strconv.FormatInt(customerID, 10))
		},
	}, "finance_transacting_parties", "sidebar_items", "payments")

	app.SetItem(financeparties.JournalSection{
		Key:   "payments",
		Title: "Payments",
		Order: 80,
		Render: func(ctx context.Context, a *core.App, customerID int64) (string, error) {
			// The same table as the party's payments page, so search, sorting, column choice and
			// paging all work in place. Its controls reload from that page's routes.
			view, err := paymentsListView(ctx, a, url.Values{}, customerID, "finance-payments-journal")
			if err != nil {
				return "", err
			}
			var buf bytes.Buffer
			if err := fragments.ListPage(view).Render(ctx, &buf); err != nil {
				return "", err
			}
			return buf.String(), nil
		},
	}, "finance_transacting_parties", "journal_sections", "payments")

	app.SetItem(dashboard.AppTile{
		Key:         "lariv.finance_payments",
		VerboseName: "Finance payments",
		Route:       routeKey(app, nameList),
		Icon:        "cash",
		Type:        dashboard.PluginTypeAddon,
	}, "dashboard", "apps", "lariv.finance_payments")
	return nil
}

type preferenceTemplateItem struct {
	AccountID      int64  `json:"account_id"`
	AccountDisplay string `json:"account_display,omitempty"`
	Formula        string `json:"formula"`
}

// renderPreferencesAddon renders the payment number format, default journal picker,
// and default journal template editor for Accounting Preferences.
func renderPreferencesAddon(ctx context.Context, app *core.App) (string, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return "", err
	}
	var fmtStr string
	err = pool.QueryRow(ctx, `SELECT COALESCE(payment_number_format, '') FROM finance_payments.payment_preferences WHERE id = 1`).Scan(&fmtStr)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if fmtStr == "" {
		fmtStr = defaultPaymentNumFmt
	}
	rows, err := pool.Query(ctx, `
		SELECT journal_id, account_id, formula
		FROM finance_payments.payment_journal_entry_item_templates
		WHERE payment_preferences_id = 1 ORDER BY id`)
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
		jidStr = strconv.FormatInt(jid, 10)
	}
	return fmt.Sprintf(
		`<lariv-input-text name="payment_number_format" label="Payment Number Format" value="%s"></lariv-input-text>`+
			`<lariv-input-foreign-key id="payment_pref_journal" name="payment_pref_journal_id" label="Default Payment Journal" value="%s" display="%s" href="/dashboard/finance/journals/select?for=payment_pref_journal" placeholder="Select journal…"></lariv-input-foreign-key>`+
			`<lariv-input-journal-template id="payment_pref_lines" name="payment_pref_lines" label="Default Payment Journal Template" account-href="/dashboard/finance/accounts/select?leaf=1" formula-placeholder="e.g. amount or -amount" items="%s"></lariv-input-journal-template>`,
		html.EscapeString(fmtStr), html.EscapeString(jidStr), html.EscapeString(journalDisplay), html.EscapeString(string(b)),
	), nil
}

func loadPaymentPrefTemplate(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}) (int64, []financecommon.TemplateLineSpec, error) {
	rows, err := q.Query(ctx, `
		SELECT journal_id, account_id, formula
		FROM finance_payments.payment_journal_entry_item_templates
		WHERE payment_preferences_id = 1 ORDER BY id`)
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

func savePaymentPrefTemplate(ctx context.Context, tx pgx.Tx, jid int64, lines []financecommon.TemplateLineSpec) error {
	if jid == 0 && len(lines) == 0 {
		_, err := tx.Exec(ctx, `DELETE FROM finance_payments.payment_journal_entry_item_templates WHERE payment_preferences_id = 1`)
		return err
	}
	if jid <= 0 {
		return errors.New("payment preferences: default journal is required when template lines are set")
	}
	if err := financecommon.ValidateTemplateLines(lines, paymentFormulaSchema); err != nil {
		return fmt.Errorf("payment preferences: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM finance_payments.payment_journal_entry_item_templates WHERE payment_preferences_id = 1`); err != nil {
		return err
	}
	for _, l := range lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO finance_payments.payment_journal_entry_item_templates (created_at, updated_at, payment_preferences_id, journal_id, account_id, formula)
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
	var fmtStr string
	err = pool.QueryRow(ctx, `SELECT COALESCE(payment_number_format, '') FROM finance_payments.payment_preferences WHERE id = 1`).Scan(&fmtStr)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if fmtStr == "" {
		fmtStr = defaultPaymentNumFmt
	}
	jid, lines, err := loadPaymentPrefTemplate(ctx, pool)
	if err != nil {
		return nil, err
	}
	var jidVal any
	if jid > 0 {
		jidVal = jid
	}
	return map[string]any{
		"payment_number_format":   fmtStr,
		"payment_pref_journal_id": jidVal,
		"payment_pref_lines":      financecommon.PrefTemplateLinesToAny(lines),
	}, nil
}

func applyPreferencesAddon(ctx context.Context, tx pgx.Tx, values map[string]any) error {
	if ok, fmtStr, err := financecommon.PrefOptString(values, "payment_number_format"); err != nil {
		return err
	} else if ok {
		fmtStr = strings.TrimSpace(fmtStr)
		if fmtStr == "" {
			fmtStr = defaultPaymentNumFmt
		}
		if err := financecommon.ValidateNumberTemplate(fmtStr); err != nil {
			return fmt.Errorf("payment_number_format: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO finance_payments.payment_preferences (id, created_at, updated_at, payment_number_format)
			VALUES (1, now(), now(), $1)
			ON CONFLICT (id) DO UPDATE SET updated_at = now(), payment_number_format = EXCLUDED.payment_number_format`, fmtStr); err != nil {
			return err
		}
	}
	hasJID, jidPtr, err := financecommon.PrefOptPositiveInt64(values, "payment_pref_journal_id")
	if err != nil {
		return err
	}
	rawLines, hasLines := values["payment_pref_lines"]
	if !hasJID && !hasLines {
		return nil
	}
	curJID, curLines, err := loadPaymentPrefTemplate(ctx, tx)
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
			return fmt.Errorf("payment preferences: %w", err)
		}
		curLines = parsed
	}
	return savePaymentPrefTemplate(ctx, tx, curJID, curLines)
}

// savePreferencesAddon validates and saves payment_number_format and replaces the
// singleton payment_journal_entry_item_templates rows inside tx. Clearing both journal
// and lines deletes the template rows.
func savePreferencesAddon(ctx context.Context, tx pgx.Tx, r *http.Request) error {
	_ = financecommon.ParseRequestForm(r)
	fmtStr := strings.TrimSpace(r.FormValue("payment_number_format"))
	if fmtStr == "" {
		fmtStr = defaultPaymentNumFmt
	}
	if err := financecommon.ValidateNumberTemplate(fmtStr); err != nil {
		return fmt.Errorf("payment_number_format: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO finance_payments.payment_preferences (id, created_at, updated_at, payment_number_format)
		VALUES (1, now(), now(), $1)
		ON CONFLICT (id) DO UPDATE SET updated_at = now(), payment_number_format = EXCLUDED.payment_number_format`, fmtStr); err != nil {
		return err
	}
	jid := parsePositiveInt64(r.FormValue("payment_pref_journal_id"))
	lines, err := financecommon.ParseTemplateLines(r.FormValue("payment_pref_lines"))
	if err != nil {
		return fmt.Errorf("payment preferences: %w", err)
	}
	return savePaymentPrefTemplate(ctx, tx, jid, lines)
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
