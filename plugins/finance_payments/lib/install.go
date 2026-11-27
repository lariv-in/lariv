package lib

import (
	"cmp"
	"context"
	"encoding/json"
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
	financecustomers "github.com/lariv-in/lariv/plugins/finance_customers/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func routeKey(app *core.App, name string) string {
	k, _ := httplib.Key(app, routeOwner, name)
	return k
}

func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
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
	}, "finance_accounts", "preferences_addons", "finance-payments")

	app.SetItem(financeaccounts.SourceDocHandler{
		Type:        PaymentSourceDocType,
		DisplayName: "Payment",
		DetailHref: func(a *core.App, id int64) string {
			return routePath(a, nameDetail, "id", strconv.FormatInt(id, 10))
		},
	}, "finance_accounts", "source_docs", PaymentSourceDocType)

	app.SetItem(financecustomers.CustomerSidebarLink{
		Key:   "payments",
		Title: "Payments",
		Order: 80,
		Href: func(a *core.App, customerID int64) string {
			return routePath(a, nameCustomerPayments, "id", strconv.FormatInt(customerID, 10))
		},
	}, "finance_customers", "sidebar_items", "payments")

	app.SetItem(financecustomers.JournalSection{
		Key:   "payments",
		Title: "Payments",
		Order: 80,
		Render: func(ctx context.Context, a *core.App, customerID int64) (string, error) {
			pool, err := poolFromBus(a)
			if err != nil {
				return "", err
			}
			rows, err := pool.Query(ctx, `
				SELECT id, number, amount, datetime
				FROM finance_payments.payments WHERE customer_id = $1
				ORDER BY datetime DESC, id DESC LIMIT 20`, customerID)
			if err != nil {
				return "", err
			}
			defer rows.Close()
			var b strings.Builder
			b.WriteString(`<lariv-table title="Payments" views="list" view="list" storage-key="customer-payments-section"><div slot="displays" data-view="list"><lariv-table-list-content><lariv-table-row header><span>Number</span><span>Amount</span><span>Date</span></lariv-table-row>`)
			for rows.Next() {
				var id int64
				var num string
				var amt any
				var dt any
				if err := rows.Scan(&id, &num, &amt, &dt); err != nil {
					return "", err
				}
				href := routePath(a, nameDetail, "id", strconv.FormatInt(id, 10))
				fmt.Fprintf(&b, `<lariv-table-row href="%s"><span>%s</span><span>%v</span><span>%v</span></lariv-table-row>`,
					html.EscapeString(href), html.EscapeString(num), amt, dt)
			}
			b.WriteString(`</lariv-table-list-content></div></lariv-table>`)
			return b.String(), rows.Err()
		},
	}, "finance_customers", "journal_sections", "payments")

	app.SetItem(dashboard.AppTile{
		Key:         "lariv.finance_payments",
		VerboseName: "Finance payments",
		Route:       routeKey(app, nameList),
		Icon:        "cash",
		Type:        dashboard.PluginTypeAddon,
	}, "dashboard", "apps", "lariv.finance_payments")
	return nil
}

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
	}
	b, _ := json.Marshal(lines)
	if len(lines) == 0 {
		b = []byte("[]")
	}
	jidStr := ""
	if jid > 0 {
		jidStr = strconv.FormatInt(jid, 10)
	}
	return fmt.Sprintf(
		`<lariv-input-text name="payment_number_format" label="Payment Number Format" value="%s"></lariv-input-text>`+
			`<lariv-input-text name="payment_pref_journal_id" label="Default Payment Journal ID" value="%s"></lariv-input-text>`+
			`<lariv-input-code-textarea name="payment_pref_lines" label="Default Payment Journal Template JSON" language="json" value="%s"></lariv-input-code-textarea>`,
		html.EscapeString(fmtStr), html.EscapeString(jidStr), html.EscapeString(string(b)),
	), nil
}

func savePreferencesAddon(ctx context.Context, tx pgx.Tx, r *http.Request) error {
	_ = r.ParseForm()
	fmtStr := strings.TrimSpace(r.FormValue("payment_number_format"))
	if fmtStr == "" {
		fmtStr = defaultPaymentNumFmt
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO finance_payments.payment_preferences (id, created_at, updated_at, payment_number_format)
		VALUES (1, now(), now(), $1)
		ON CONFLICT (id) DO UPDATE SET updated_at = now(), payment_number_format = EXCLUDED.payment_number_format`, fmtStr); err != nil {
		return err
	}
	jid := parsePositiveInt64(r.FormValue("payment_pref_journal_id"))
	linesRaw := strings.TrimSpace(r.FormValue("payment_pref_lines"))
	if jid == 0 && (linesRaw == "" || linesRaw == "[]") {
		return nil
	}
	if jid <= 0 {
		return errors.New("payment preferences: default journal is required when template lines are set")
	}
	lines, err := financecommon.ParseTemplateLines(linesRaw)
	if err != nil {
		return fmt.Errorf("payment preferences: %w", err)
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
