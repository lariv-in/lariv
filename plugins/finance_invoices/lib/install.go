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
	financecreditnotes "github.com/lariv-in/lariv/plugins/finance_creditnotes/lib"
	"github.com/lariv-in/lariv/plugins/finance_invoices/lib/fragments"
	financepayments "github.com/lariv-in/lariv/plugins/finance_payments/lib"
	financeparties "github.com/lariv-in/lariv/plugins/finance_transacting_parties/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func routeKey(app *core.App, name string) string {
	k, _ := httplib.Key(app, routeOwner, name)
	return k
}

func sourceDocDetailHref(app *core.App, docType string, id int64) string {
	m, ok := app.GetItem[*map[string]any]("finance_accounts", "source_docs")
	if !ok || m == nil {
		return ""
	}
	if h, ok := (*m)[docType].(financeaccounts.SourceDocHandler); ok && h.DetailHref != nil {
		return h.DetailHref(app, id)
	}
	return ""
}

// Install registers invoice search models, schema migrations, bus services,
// HTML fragments, guarded HTTP routes, and sibling accounting integrations
// (finance_accounts sidebar/preferences/source-doc handler, credit-note and
// payment delete/preview hooks when present, and transacting-party links/journal section).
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
		Read:   readPreferencesAddon,
		Apply:  applyPreferencesAddon,
	}, "finance_accounts", "preferences_addons", "finance-invoices")

	app.SetItem(financeaccounts.SourceDocHandler{
		Type:        PostedInvoiceSourceDocType,
		DisplayName: "Posted Invoice",
		DetailHref: func(a *core.App, id int64) string {
			return routePath(a, namePostedDetail, "id", strconv.FormatInt(id, 10))
		},
		LoadLabel: func(ctx context.Context, id int64) (string, error) {
			pool, err := poolFromBus(app)
			if err != nil {
				return "", err
			}
			var num string
			err = pool.QueryRow(ctx, `SELECT number FROM finance_invoices.posted_invoices WHERE id = $1`, id).Scan(&num)
			return num, err
		},
		GenerateJournalEntryItems: func(ctx context.Context, tx pgx.Tx, id int64) (financeaccounts.GeneratedJournalEntry, error) {
			return generatePostedInvoiceJournalEntryItems(ctx, app, tx, id)
		},
		DeleteSourceDoc: func(ctx context.Context, tx pgx.Tx, id int64) error {
			if _, err := tx.Exec(ctx, `DELETE FROM finance_invoices.invoice_paid_amounts WHERE posted_invoice_id = $1`, id); err != nil {
				return err
			}
			// Deprecated: paid_invoices cleanup retained purely for FK safety on historical rows.
			if _, err := tx.Exec(ctx, `DELETE FROM finance_invoices.paid_invoices WHERE posted_invoice_id = $1`, id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM finance_invoices.partially_paid_invoices WHERE posted_invoice_id = $1`, id); err != nil {
				return err
			}
			var creditNoteID int64
			err := tx.QueryRow(ctx, `SELECT credit_note_id FROM finance_invoices.cancelled_invoices WHERE posted_invoice_id = $1`, id).Scan(&creditNoteID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM finance_invoices.cancelled_invoices WHERE posted_invoice_id = $1`, id); err != nil {
				return err
			}
			if err == nil && creditNoteID > 0 {
				if _, err := tx.Exec(ctx, `DELETE FROM finance_creditnotes.credit_notes WHERE id = $1`, creditNoteID); err != nil {
					return err
				}
			}
			_, err = tx.Exec(ctx, `DELETE FROM finance_invoices.posted_invoices WHERE id = $1`, id)
			return err
		},
		DependentDocs: func(ctx context.Context, id int64) ([]financeaccounts.DependentDoc, error) {
			pool, err := poolFromBus(app)
			if err != nil {
				return nil, err
			}
			var out []financeaccounts.DependentDoc
			ipaRows, err := pool.Query(ctx, `
				SELECT ipa.amount::text, ipa.payment_id, COALESCE(p.number, '')
				FROM finance_invoices.invoice_paid_amounts ipa
				LEFT JOIN finance_payments.payments p ON p.id = ipa.payment_id
				WHERE ipa.posted_invoice_id = $1
				ORDER BY ipa.id`, id)
			if err != nil {
				return nil, err
			}
			for ipaRows.Next() {
				var amtStr, pNum string
				var pID int64
				if err := ipaRows.Scan(&amtStr, &pID, &pNum); err != nil {
					ipaRows.Close()
					return nil, err
				}
				out = append(out, financeaccounts.DependentDoc{
					Label: "Partially Paid Amount (will be removed)",
					Value: fmt.Sprintf("%s (payment %s #%d)", amtStr, pNum, pID),
					Href:  sourceDocDetailHref(app, financepayments.PaymentSourceDocType, pID),
				})
			}
			ipaRows.Close()
			if err := ipaRows.Err(); err != nil {
				return nil, err
			}
			// Deprecated: paid_invoices link preview retained for historical rows.
			rows, err := pool.Query(ctx, `
				SELECT 'Paid Invoice Link (will be removed)', p.id, p.number
				FROM finance_invoices.paid_invoices pi
				JOIN finance_payments.payments p ON p.id = pi.payment_id
				WHERE pi.posted_invoice_id = $1
				UNION ALL
				SELECT 'Partially Paid Invoice Link (will be removed)', p.id, p.number
				FROM finance_invoices.partially_paid_invoices pp
				JOIN finance_payments.payments p ON p.id = pp.payment_id
				WHERE pp.posted_invoice_id = $1`, id)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var label, pNum string
				var pID int64
				if err := rows.Scan(&label, &pID, &pNum); err != nil {
					rows.Close()
					return nil, err
				}
				out = append(out, financeaccounts.DependentDoc{
					Label: label,
					Value: fmt.Sprintf("%s (#%d)", pNum, pID),
					Href:  sourceDocDetailHref(app, financepayments.PaymentSourceDocType, pID),
				})
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return nil, err
			}
			var cid, cnID int64
			var cNum, cnNum string
			err = pool.QueryRow(ctx, `
				SELECT ci.id, ci.number, cn.id, cn.credit_note_number
				FROM finance_invoices.cancelled_invoices ci
				JOIN finance_creditnotes.credit_notes cn ON cn.id = ci.credit_note_id
				WHERE ci.posted_invoice_id = $1`, id).Scan(&cid, &cNum, &cnID, &cnNum)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
			if err == nil {
				out = append(out,
					financeaccounts.DependentDoc{
						Label: "Cancelled Invoice (will be deleted)",
						Value: fmt.Sprintf("%s (#%d)", cNum, cid),
						Href:  routePath(app, nameCancelledDetail, "id", strconv.FormatInt(cid, 10)),
					},
					financeaccounts.DependentDoc{
						Label: "Credit Note (will be deleted)",
						Value: fmt.Sprintf("%s (#%d)", cnNum, cnID),
						Href:  sourceDocDetailHref(app, financecreditnotes.CreditNoteSourceDocType, cnID),
					},
				)
			}
			return out, nil
		},
	}, "finance_accounts", "source_docs", PostedInvoiceSourceDocType)

	if _, ok := app.GetItem[*map[string]any]("finance_creditnotes", "before_delete_hooks"); ok {
		app.SetItem(financecreditnotes.BeforeDeleteCreditNoteHook(func(ctx context.Context, tx pgx.Tx, creditNoteID int64) error {
			_, err := tx.Exec(ctx, `DELETE FROM finance_invoices.cancelled_invoices WHERE credit_note_id = $1`, creditNoteID)
			return err
		}), "finance_creditnotes", "before_delete_hooks", "finance_invoices")
	}
	if _, ok := app.GetItem[*map[string]any]("finance_creditnotes", "preview_delete_hooks"); ok {
		app.SetItem(financecreditnotes.PreviewDeleteCreditNoteHook(func(ctx context.Context, creditNoteID int64) ([]financeaccounts.DependentDoc, error) {
			pool, err := poolFromBus(app)
			if err != nil {
				return nil, err
			}
			var cid int64
			var cNum string
			err = pool.QueryRow(ctx, `SELECT id, number FROM finance_invoices.cancelled_invoices WHERE credit_note_id = $1`, creditNoteID).Scan(&cid, &cNum)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			return []financeaccounts.DependentDoc{{
				Label: "Cancelled Invoice (will be deleted)",
				Value: fmt.Sprintf("%s (#%d)", cNum, cid),
				Href:  routePath(app, nameCancelledDetail, "id", strconv.FormatInt(cid, 10)),
			}}, nil
		}), "finance_creditnotes", "preview_delete_hooks", "finance_invoices")
	}
	if _, ok := app.GetItem[*map[string]any]("finance_payments", "preview_delete_hooks"); ok {
		app.SetItem(financepayments.PreviewDeletePaymentHook(func(ctx context.Context, paymentID int64) ([]financeaccounts.DependentDoc, error) {
			pool, err := poolFromBus(app)
			if err != nil {
				return nil, err
			}
			var out []financeaccounts.DependentDoc
			ipaRows, err := pool.Query(ctx, `
				SELECT p.id, p.number, ipa.amount::text
				FROM finance_invoices.invoice_paid_amounts ipa
				JOIN finance_invoices.posted_invoices p ON p.id = ipa.posted_invoice_id
				WHERE ipa.payment_id = $1
				ORDER BY ipa.id`, paymentID)
			if err != nil {
				return nil, err
			}
			for ipaRows.Next() {
				var invID int64
				var invNum, amtStr string
				if err := ipaRows.Scan(&invID, &invNum, &amtStr); err != nil {
					ipaRows.Close()
					return nil, err
				}
				out = append(out, financeaccounts.DependentDoc{
					Label: "Partially Paid Invoice Amount (blocks deletion)",
					Value: fmt.Sprintf("%s (#%d, %s)", invNum, invID, amtStr),
					Href:  routePath(app, namePostedDetail, "id", strconv.FormatInt(invID, 10)),
				})
			}
			ipaRows.Close()
			if err := ipaRows.Err(); err != nil {
				return nil, err
			}
			// Deprecated: paid_invoices link preview retained for historical rows.
			rows, err := pool.Query(ctx, `
				SELECT 'Paid Invoice Link (will be removed)', p.id, p.number
				FROM finance_invoices.paid_invoices pi
				JOIN finance_invoices.posted_invoices p ON p.id = pi.posted_invoice_id
				WHERE pi.payment_id = $1
				UNION ALL
				SELECT 'Partially Paid Invoice Link (will be removed)', p.id, p.number
				FROM finance_invoices.partially_paid_invoices pp
				JOIN finance_invoices.posted_invoices p ON p.id = pp.posted_invoice_id
				WHERE pp.payment_id = $1`, paymentID)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			for rows.Next() {
				var label, invNum string
				var invID int64
				if err := rows.Scan(&label, &invID, &invNum); err != nil {
					return nil, err
				}
				out = append(out, financeaccounts.DependentDoc{
					Label: label,
					Value: fmt.Sprintf("%s (#%d)", invNum, invID),
					Href:  routePath(app, namePostedDetail, "id", strconv.FormatInt(invID, 10)),
				})
			}
			return out, rows.Err()
		}), "finance_payments", "preview_delete_hooks", "finance_invoices")
	}

	if _, ok := app.GetItem[*map[string]any]("finance_payments", "before_delete_hooks"); ok {
		app.SetItem(financepayments.BeforeDeletePaymentHook(func(ctx context.Context, tx pgx.Tx, paymentID int64) error {
			var linkedCount int
			if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM finance_invoices.invoice_paid_amounts WHERE payment_id = $1`, paymentID).Scan(&linkedCount); err != nil {
				return err
			}
			if linkedCount > 0 {
				return fmt.Errorf("cannot delete payment #%d: it is linked to %d posted invoice payment record(s); remove those links first", paymentID, linkedCount)
			}
			var ppID int64
			err := tx.QueryRow(ctx, `SELECT id FROM finance_invoices.partially_paid_invoices WHERE payment_id = $1`, paymentID).Scan(&ppID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err == nil {
				if _, err := tx.Exec(ctx, `UPDATE finance_invoices.partially_paid_invoices SET prior_partially_paid_invoice_id = NULL WHERE prior_partially_paid_invoice_id = $1`, ppID); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE finance_invoices.paid_invoices SET prior_partially_paid_invoice_id = NULL WHERE prior_partially_paid_invoice_id = $1`, ppID); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `DELETE FROM finance_invoices.partially_paid_invoices WHERE id = $1`, ppID); err != nil {
					return err
				}
			}
			// Deprecated: paid_invoices cleanup retained purely for FK safety on historical rows.
			if _, err := tx.Exec(ctx, `DELETE FROM finance_invoices.paid_invoices WHERE payment_id = $1`, paymentID); err != nil {
				return err
			}
			return nil
		}), "finance_payments", "before_delete_hooks", "finance_invoices")
	}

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
	var companyID, signatureVNodeID *int64
	var defaultRefs [][2]string
	err = pool.QueryRow(ctx, `
		SELECT COALESCE(invoice_number_format, ''), COALESCE(quotation_number_format, ''), COALESCE(invoice_pdf_template, ''), company_id, signature_vnode_id, COALESCE(default_references, '[]'::jsonb)
		FROM finance_invoices.invoice_preferences WHERE id = 1`).Scan(&fmtStr, &quotFmtStr, &tmplStr, &companyID, &signatureVNodeID, &defaultRefs)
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
	var sigVal, sigDisp, sigHref string
	if signatureVNodeID != nil && *signatureVNodeID > 0 {
		sigVal = strconv.FormatInt(*signatureVNodeID, 10)
		_ = pool.QueryRow(ctx, `SELECT filesystem.decode_label(path) FROM filesystem.filesystem_nodes WHERE id = $1`, *signatureVNodeID).Scan(&sigDisp)
		sigDisp = strings.TrimSpace(sigDisp)
	}
	if href, pathErr := httplib.Path(app, "filesystem", "file_select"); pathErr == nil && href != "" {
		sigHref = href + "?for=invoice_signature"
	}
	return fmt.Sprintf(
		`<lariv-input-text name="invoice_number_format" label="Invoice Number Format" value="%s"></lariv-input-text>`+
			`<lariv-input-text name="quotation_number_format" label="Quotation Number Format" value="%s"></lariv-input-text>`+
			`<lariv-input-foreign-key id="invoice_company" name="company_id" label="Company" value="%s" display="%s" href="%s?for=invoice_company" placeholder="Select a company…"></lariv-input-foreign-key>`+
			`<lariv-input-foreign-key id="invoice_signature" name="signature_vnode_id" label="Signature" value="%s" display="%s" href="%s" placeholder="Select a signature…"></lariv-input-foreign-key>`+
			`<lariv-input-key-value name="default_references" label="Default Invoice Reference Field" value="%s"></lariv-input-key-value>`+
			`<lariv-input-code-textarea name="invoice_pdf_template" label="Invoice Typst Template" language="typst" value="%s"></lariv-input-code-textarea>`,
		html.EscapeString(fmtStr), html.EscapeString(quotFmtStr), html.EscapeString(companyVal), html.EscapeString(companyDisp), html.EscapeString(companyHref), html.EscapeString(sigVal), html.EscapeString(sigDisp), html.EscapeString(sigHref), html.EscapeString(financecommon.MarshalReferencesJSON(defaultRefs)), html.EscapeString(tmplStr),
	), nil
}

type invoicePreferencesData struct {
	fmtStr           string
	quotFmtStr       string
	tmplStr          string
	companyID        *int64
	signatureVNodeID *int64
	defaultRefs      [][2]string
}

func loadInvoicePreferences(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) (invoicePreferencesData, error) {
	var p invoicePreferencesData
	err := q.QueryRow(ctx, `
		SELECT COALESCE(invoice_number_format, ''), COALESCE(quotation_number_format, ''), COALESCE(invoice_pdf_template, ''), company_id, signature_vnode_id, COALESCE(default_references, '[]'::jsonb)
		FROM finance_invoices.invoice_preferences WHERE id = 1`).
		Scan(&p.fmtStr, &p.quotFmtStr, &p.tmplStr, &p.companyID, &p.signatureVNodeID, &p.defaultRefs)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return invoicePreferencesData{}, err
	}
	if p.fmtStr == "" {
		p.fmtStr = defaultInvoiceNumFmt
	}
	if p.quotFmtStr == "" {
		p.quotFmtStr = defaultQuotationNumFmt
	}
	if p.tmplStr == "" {
		p.tmplStr = defaultInvoiceTypstTemplate
	}
	return p, nil
}

func saveInvoicePreferences(ctx context.Context, tx pgx.Tx, p invoicePreferencesData) error {
	p.fmtStr = strings.TrimSpace(p.fmtStr)
	if p.fmtStr == "" {
		p.fmtStr = defaultInvoiceNumFmt
	}
	if err := financecommon.ValidateNumberTemplate(p.fmtStr); err != nil {
		return fmt.Errorf("invoice_number_format: %w", err)
	}
	p.quotFmtStr = strings.TrimSpace(p.quotFmtStr)
	if p.quotFmtStr == "" {
		p.quotFmtStr = defaultQuotationNumFmt
	}
	if err := financecommon.ValidateNumberTemplate(p.quotFmtStr); err != nil {
		return fmt.Errorf("quotation_number_format: %w", err)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO finance_invoices.invoice_preferences (id, created_at, updated_at, invoice_number_format, quotation_number_format, company_id, signature_vnode_id, invoice_pdf_template, default_references)
		VALUES (1, now(), now(), $1, $2, $3, $4, NULLIF($5, ''), $6)
		ON CONFLICT (id) DO UPDATE SET updated_at = now(), invoice_number_format = EXCLUDED.invoice_number_format, quotation_number_format = EXCLUDED.quotation_number_format, company_id = EXCLUDED.company_id, signature_vnode_id = EXCLUDED.signature_vnode_id, invoice_pdf_template = EXCLUDED.invoice_pdf_template, default_references = EXCLUDED.default_references`,
		p.fmtStr, p.quotFmtStr, p.companyID, p.signatureVNodeID, p.tmplStr, financecommon.NormalizeReferences(p.defaultRefs))
	return err
}

func readPreferencesAddon(ctx context.Context, app *core.App) (map[string]any, error) {
	pool, err := poolFromBus(app)
	if err != nil {
		return nil, err
	}
	p, err := loadInvoicePreferences(ctx, pool)
	if err != nil {
		return nil, err
	}
	var companyID, sigID any
	if p.companyID != nil {
		companyID = *p.companyID
	}
	if p.signatureVNodeID != nil {
		sigID = *p.signatureVNodeID
	}
	return map[string]any{
		"invoice_number_format":   p.fmtStr,
		"quotation_number_format": p.quotFmtStr,
		"company_id":              companyID,
		"signature_vnode_id":      sigID,
		"default_references":      financecommon.PrefReferencesToAny(p.defaultRefs),
		"invoice_pdf_template":    p.tmplStr,
	}, nil
}

func applyPreferencesAddon(ctx context.Context, tx pgx.Tx, values map[string]any) error {
	p, err := loadInvoicePreferences(ctx, tx)
	if err != nil {
		return err
	}
	if ok, s, err := financecommon.PrefOptString(values, "invoice_number_format"); err != nil {
		return err
	} else if ok {
		p.fmtStr = s
	}
	if ok, s, err := financecommon.PrefOptString(values, "quotation_number_format"); err != nil {
		return err
	} else if ok {
		p.quotFmtStr = s
	}
	if ok, id, err := financecommon.PrefOptPositiveInt64(values, "company_id"); err != nil {
		return err
	} else if ok {
		p.companyID = id
	}
	if ok, id, err := financecommon.PrefOptPositiveInt64(values, "signature_vnode_id"); err != nil {
		return err
	} else if ok {
		p.signatureVNodeID = id
	}
	if rawRefs, ok := values["default_references"]; ok {
		refs, err := financecommon.PrefParseReferences(rawRefs)
		if err != nil {
			return fmt.Errorf("default_references: %w", err)
		}
		p.defaultRefs = refs
	}
	if ok, s, err := financecommon.PrefOptString(values, "invoice_pdf_template"); err != nil {
		return err
	} else if ok {
		p.tmplStr = s
	}
	return saveInvoicePreferences(ctx, tx, p)
}

func savePreferencesAddon(ctx context.Context, tx pgx.Tx, r *http.Request) error {
	_ = financecommon.ParseRequestForm(r)
	var companyID *int64
	if id := parsePositiveInt64(r.FormValue("company_id")); id > 0 {
		companyID = &id
	}
	var signatureVNodeID *int64
	if id := parsePositiveInt64(r.FormValue("signature_vnode_id")); id > 0 {
		signatureVNodeID = &id
	}
	defaultRefs, err := financecommon.ParseReferencesJSON(r.FormValue("default_references"))
	if err != nil {
		return fmt.Errorf("default_references: %w", err)
	}
	return saveInvoicePreferences(ctx, tx, invoicePreferencesData{
		fmtStr:           r.FormValue("invoice_number_format"),
		quotFmtStr:       r.FormValue("quotation_number_format"),
		companyID:        companyID,
		signatureVNodeID: signatureVNodeID,
		defaultRefs:      defaultRefs,
		tmplStr:          r.FormValue("invoice_pdf_template"),
	})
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
