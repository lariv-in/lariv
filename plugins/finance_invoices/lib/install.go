package lib

import (
	"bytes"
	"cmp"
	"context"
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
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	"github.com/lariv-in/lariv/plugins/finance_invoices/lib/fragments"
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
		GenerateJournalEntryItems: func(ctx context.Context, tx pgx.Tx, id int64) (financeaccounts.GeneratedJournalEntry, error) {
			return generatePostedInvoiceJournalEntryItems(ctx, app, tx, id)
		},
	}, "finance_accounts", "source_docs", PostedInvoiceSourceDocType)

	app.SetItem(financeparties.TransactingPartySidebarLink{
		Key:   "invoices",
		Title: "Invoices",
		Order: 50,
		Href: func(a *core.App, customerID int64) string {
			return routePath(a, nameTransactingPartyInvoices, "id", strconv.FormatInt(customerID, 10))
		},
	}, "finance_transacting_parties", "sidebar_items", "invoices")

	app.SetItem(financeparties.JournalSection{
		Key:   "invoices",
		Title: "Invoices",
		Order: 40,
		Render: func(ctx context.Context, a *core.App, customerID int64) (string, error) {
			// The same table as the party's invoices page, so search, sorting, column choice and
			// paging all work in place. Its controls reload from that page's routes.
			view, err := invoiceHubView(ctx, a, url.Values{}, KindPosted, customerID, "finance-invoices-journal")
			if err != nil {
				return "", err
			}
			var buf bytes.Buffer
			if err := fragments.HubPage(view).Render(ctx, &buf); err != nil {
				return "", err
			}
			return buf.String(), nil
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
	var companyID *int64
	err = pool.QueryRow(ctx, `
		SELECT COALESCE(invoice_number_format, ''), COALESCE(quotation_number_format, ''), COALESCE(invoice_pdf_template, ''), company_id
		FROM finance_invoices.invoice_preferences WHERE id = 1`).Scan(&fmtStr, &quotFmtStr, &tmplStr, &companyID)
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
	var companyVal, companyDisp string
	if companyID != nil && *companyID > 0 {
		companyVal = strconv.FormatInt(*companyID, 10)
		_ = pool.QueryRow(ctx, `SELECT name FROM companies.companies WHERE id = $1`, *companyID).Scan(&companyDisp)
	}
	companyHref, _ := httplib.Path(app, "companies", "select")
	return fmt.Sprintf(
		`<lariv-input-text name="invoice_number_format" label="Invoice Number Format" value="%s"></lariv-input-text>`+
			`<lariv-input-text name="quotation_number_format" label="Quotation Number Format" value="%s"></lariv-input-text>`+
			`<lariv-input-foreign-key id="invoice_company" name="company_id" label="Company" value="%s" display="%s" href="%s?for=invoice_company" placeholder="Select a company…"></lariv-input-foreign-key>`+
			`<lariv-input-code-textarea name="invoice_pdf_template" label="Invoice Typst Template" language="typst" value="%s"></lariv-input-code-textarea>`,
		html.EscapeString(fmtStr), html.EscapeString(quotFmtStr), html.EscapeString(companyVal), html.EscapeString(companyDisp), html.EscapeString(companyHref), html.EscapeString(tmplStr),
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
	var companyID *int64
	if id := parsePositiveInt64(r.FormValue("company_id")); id > 0 {
		companyID = &id
	}
	tmplStr := r.FormValue("invoice_pdf_template")
	_, err := tx.Exec(ctx, `
		INSERT INTO finance_invoices.invoice_preferences (id, created_at, updated_at, invoice_number_format, quotation_number_format, company_id, invoice_pdf_template)
		VALUES (1, now(), now(), $1, $2, $3, NULLIF($4, ''))
		ON CONFLICT (id) DO UPDATE SET updated_at = now(), invoice_number_format = EXCLUDED.invoice_number_format, quotation_number_format = EXCLUDED.quotation_number_format, company_id = EXCLUDED.company_id, invoice_pdf_template = EXCLUDED.invoice_pdf_template`,
		fmtStr, quotFmtStr, companyID, tmplStr)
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
