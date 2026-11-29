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
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	financeparties "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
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
		Key:      "invoices",
		Label:    "Invoices",
		Order:    100,
		Icon:     "file-invoice",
		External: true,
		Children: []financeaccounts.SidebarItem{
			{Key: "invoices-quotations", Label: "Quotations", Order: 10, RouteKey: routeKey(app, nameQuotationsList)},
			{Key: "invoices-drafts", Label: "Draft Invoices", Order: 20, RouteKey: routeKey(app, nameDraftsList)},
			{Key: "invoices-posted", Label: "Posted Invoices", Order: 30, RouteKey: routeKey(app, namePostedList)},
			{Key: "invoices-cancelled", Label: "Cancelled Invoices", Order: 40, RouteKey: routeKey(app, nameCancelledList)},
		},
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

	app.SetItem(financeparties.TransactingPartySidebarLink{
		Key:   "invoices",
		Title: "Invoices",
		Order: 50,
		Href: func(a *core.App, customerID int64) string {
			return routePath(a, namePostedList)
		},
	}, "finance_transacting_parties", "sidebar_items", "invoices")

	app.SetItem(financeparties.JournalSection{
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
				WHERE p.transacting_party_id = $1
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
	}, "finance_transacting_parties", "journal_sections", "invoices")
	return nil
}

func renderPreferencesAddon(ctx context.Context, app *core.App) (string, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return "", err
	}
	var fmtStr, quotFmtStr, tmplStr string
	var defaultBankAcctID *int64
	err = pool.QueryRow(ctx, `
		SELECT COALESCE(invoice_number_format, ''), COALESCE(quotation_number_format, ''), COALESCE(invoice_pdf_template, ''), default_bank_account_id
		FROM finance_invoices.invoice_preferences WHERE id = 1`).Scan(&fmtStr, &quotFmtStr, &tmplStr, &defaultBankAcctID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if fmtStr == "" {
		fmtStr = defaultInvoiceNumFmt
	}
	if quotFmtStr == "" {
		quotFmtStr = defaultQuotationNumFmt
	}
	if tmplStr == "" {
		tmplStr = defaultInvoiceTypstTemplate
	}
	var bankVal, bankDisp string
	if defaultBankAcctID != nil && *defaultBankAcctID > 0 {
		bankVal = strconv.FormatInt(*defaultBankAcctID, 10)
		bankDisp = financecommon.BankAccountLabel(ctx, pool, *defaultBankAcctID)
	}
	return fmt.Sprintf(
		`<lariv-input-text name="invoice_number_format" label="Invoice Number Format" value="%s"></lariv-input-text>`+
			`<lariv-input-text name="quotation_number_format" label="Quotation Number Format" value="%s"></lariv-input-text>`+
			`<lariv-input-foreign-key id="invoice_default_bank_account" name="default_bank_account_id" label="Default Bank Account" value="%s" display="%s" href="/dashboard/bank-accounts/pick?for=invoice_default_bank_account" placeholder="Select bank account…"></lariv-input-foreign-key>`+
			`<lariv-input-code-textarea name="invoice_pdf_template" label="Invoice Typst Template" language="typst" value="%s"></lariv-input-code-textarea>`,
		html.EscapeString(fmtStr), html.EscapeString(quotFmtStr), html.EscapeString(bankVal), html.EscapeString(bankDisp), html.EscapeString(tmplStr),
	), nil
}

func savePreferencesAddon(ctx context.Context, tx pgx.Tx, r *http.Request) error {
	_ = financecommon.ParseRequestForm(r)
	fmtStr := strings.TrimSpace(r.FormValue("invoice_number_format"))
	if fmtStr == "" {
		fmtStr = defaultInvoiceNumFmt
	}
	if err := financecommon.ValidateNumberTemplate(fmtStr); err != nil {
		return fmt.Errorf("invoice_number_format: %w", err)
	}
	quotFmtStr := strings.TrimSpace(r.FormValue("quotation_number_format"))
	if quotFmtStr == "" {
		quotFmtStr = defaultQuotationNumFmt
	}
	if err := financecommon.ValidateNumberTemplate(quotFmtStr); err != nil {
		return fmt.Errorf("quotation_number_format: %w", err)
	}
	var defaultBankAcctID *int64
	if bid := parsePositiveInt64(r.FormValue("default_bank_account_id")); bid > 0 {
		defaultBankAcctID = &bid
	}
	tmplStr := r.FormValue("invoice_pdf_template")
	_, err := tx.Exec(ctx, `
		INSERT INTO finance_invoices.invoice_preferences (id, created_at, updated_at, invoice_number_format, quotation_number_format, default_bank_account_id, invoice_pdf_template)
		VALUES (1, now(), now(), $1, $2, $3, NULLIF($4, ''))
		ON CONFLICT (id) DO UPDATE SET updated_at = now(), invoice_number_format = EXCLUDED.invoice_number_format, quotation_number_format = EXCLUDED.quotation_number_format, default_bank_account_id = EXCLUDED.default_bank_account_id, invoice_pdf_template = EXCLUDED.invoice_pdf_template`,
		fmtStr, quotFmtStr, defaultBankAcctID, tmplStr)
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
