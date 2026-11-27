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
		Key:         "invoices",
		Label:       "Invoices",
		Order:       100,
		Icon:        "file-invoice",
		RouteKey:    routeKey(app, nameHub),
		MatchPrefix: []string{"/dashboard/finance-invoices"},
		External:    true,
	}, "finance_accounts", "sidebar_items", "invoices")

	app.SetItem(financeaccounts.PreferencesAddon{
		ID:     "finance-invoices",
		Title:  "Invoices",
		Order:  100,
		Render: renderPreferencesAddon,
		Save:   savePreferencesAddon,
	}, "finance_accounts", "preferences_addons", "finance-invoices")

	app.SetItem(financeaccounts.SourceDocHandler{
		Type:        PostedInvoiceSourceDocType,
		DisplayName: "Posted Invoice",
		DetailHref: func(a *core.App, id int64) string {
			return routePath(a, namePostedDetail, "id", strconv.FormatInt(id, 10))
		},
	}, "finance_accounts", "source_docs", PostedInvoiceSourceDocType)

	app.SetItem(financecustomers.CustomerSidebarLink{
		Key:   "invoices",
		Title: "Invoices",
		Order: 50,
		Href: func(a *core.App, customerID int64) string {
			return routePath(a, nameHub) + "?tab=posted"
		},
	}, "finance_customers", "sidebar_items", "invoices")

	app.SetItem(financecustomers.JournalSection{
		Key:   "invoices",
		Title: "Invoices",
		Order: 40,
		Render: func(ctx context.Context, a *core.App, customerID int64) (string, error) {
			pool, err := poolFromBus(a)
			if err != nil {
				return "", err
			}
			rows, err := pool.Query(ctx, `
				SELECT p.id, p.number, p.datetime, COALESCE(SUM(l.pre_tax_amount), 0)
				FROM finance_invoices.posted_invoices p
				LEFT JOIN finance_invoices.posted_invoice_lines l ON l.posted_invoice_id = p.id
				WHERE p.customer_id = $1
				GROUP BY p.id ORDER BY p.datetime DESC, p.id DESC LIMIT 20`, customerID)
			if err != nil {
				return "", err
			}
			defer rows.Close()
			var b strings.Builder
			b.WriteString(`<lariv-table title="Invoices" views="list" view="list" storage-key="customer-invoices-section"><div slot="displays" data-view="list"><lariv-table-list-content><lariv-table-row header><span>Number</span><span>Date</span><span>Total</span></lariv-table-row>`)
			for rows.Next() {
				var id int64
				var num string
				var dt, tot any
				if err := rows.Scan(&id, &num, &dt, &tot); err != nil {
					return "", err
				}
				href := routePath(a, namePostedDetail, "id", strconv.FormatInt(id, 10))
				fmt.Fprintf(&b, `<lariv-table-row href="%s"><span>%s</span><span>%v</span><span>%v</span></lariv-table-row>`,
					html.EscapeString(href), html.EscapeString(num), dt, tot)
			}
			b.WriteString(`</lariv-table-list-content></div></lariv-table>`)
			return b.String(), rows.Err()
		},
	}, "finance_customers", "journal_sections", "invoices")

	app.SetItem(dashboard.AppTile{
		Key:         "lariv.finance_invoices",
		VerboseName: "Finance invoices",
		Route:       routeKey(app, nameHub),
		Icon:        "file-invoice",
		Type:        dashboard.PluginTypeApp,
	}, "dashboard", "apps", "lariv.finance_invoices")
	return nil
}

func renderPreferencesAddon(ctx context.Context, app *core.App) (string, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return "", err
	}
	var fmtStr, tmplStr string
	err = pool.QueryRow(ctx, `
		SELECT COALESCE(invoice_number_format, ''), COALESCE(invoice_pdf_template, '')
		FROM finance_invoices.invoice_preferences WHERE id = 1`).Scan(&fmtStr, &tmplStr)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if fmtStr == "" {
		fmtStr = defaultInvoiceNumFmt
	}
	if tmplStr == "" {
		tmplStr = defaultInvoiceTypstTemplate
	}
	return fmt.Sprintf(
		`<lariv-input-text name="invoice_number_format" label="Invoice Number Format" value="%s"></lariv-input-text>`+
			`<lariv-input-code-textarea name="invoice_pdf_template" label="Invoice Typst Template" language="typst" value="%s"></lariv-input-code-textarea>`,
		html.EscapeString(fmtStr), html.EscapeString(tmplStr),
	), nil
}

func savePreferencesAddon(ctx context.Context, tx pgx.Tx, r *http.Request) error {
	_ = r.ParseForm()
	fmtStr := strings.TrimSpace(r.FormValue("invoice_number_format"))
	if fmtStr == "" {
		fmtStr = defaultInvoiceNumFmt
	}
	tmplStr := r.FormValue("invoice_pdf_template")
	_, err := tx.Exec(ctx, `
		INSERT INTO finance_invoices.invoice_preferences (id, created_at, updated_at, invoice_number_format, invoice_pdf_template)
		VALUES (1, now(), now(), $1, NULLIF($2, ''))
		ON CONFLICT (id) DO UPDATE SET updated_at = now(), invoice_number_format = EXCLUDED.invoice_number_format, invoice_pdf_template = EXCLUDED.invoice_pdf_template`,
		fmtStr, tmplStr)
	return err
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
