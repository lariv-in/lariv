package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers the six read-only invoice Lua bindings in script_env and
// the four HITL-gated invoice mutation bindings in script_env. Missing
// registrar services are silently skipped; a nil app returns an error.
func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installScriptBindings(app)
	if err := installHITLBindings(app); err != nil {
		return err
	}
	return nil
}

// installScriptBindings registers search_invoices, get_invoice, and the four
// kind-specific detail aliases when script_env.services.register_contextual is present.
func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	regCtx("search_invoices", `search_invoices({ tab?, query?, limit? }) -> { results: [{ id, kind, number, status, transacting_party_id, datetime, delivery_date, due_date, references, payment_reference, bank_account_id, bank_account, remarks, total }] } // tab is "quotations" | "drafts" | "posted" | "cancelled" (default "drafts"); status is "Not Sent" | "Sent" | "Partially Paid" | "Paid"; due_date is YYYY-MM-DD|nil`, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			var tab, q string
			limit := 20
			if len(args) > 0 && args[0] != nil {
				if obj, ok := args[0].(map[string]any); ok {
					tab, _ = obj["tab"].(string)
					q, _ = obj["query"].(string)
					if l, ok := asInt64(obj["limit"]); ok && l > 0 {
						limit = int(l)
					}
				}
			}
			fn, ok := c.App.GetItem[financeinvoices.SearchInvoicesFunc]("finance_invoices", "services", "search_invoices")
			if !ok || fn == nil {
				return nil, errors.New("finance_invoices.services.search_invoices not available")
			}
			rows, err := fn(c.Context, tab, q, limit)
			if err != nil {
				return nil, err
			}
			loc := usersLib.Location(c.App, c.Context)
			results := make([]map[string]any, 0, len(rows))
			for _, r := range rows {
				results = append(results, invoiceSummaryMap(r, loc))
			}
			return map[string]any{"results": results}, nil
		})
	})

	registerGetInvoice := func(name, doc string, fixedKind financeinvoices.DetailKind) {
		regCtx(name, doc, func(_ scriptenv.Ctx) scriptenv.Binding {
			return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
				if len(args) == 0 {
					return nil, errors.New(name + " requires an object argument")
				}
				obj, ok := args[0].(map[string]any)
				if !ok || obj == nil {
					return nil, errors.New(name + " requires an object argument")
				}
				id, ok := asInt64(obj["id"])
				if !ok || id <= 0 {
					return nil, errors.New(name + " requires a positive id")
				}
				kind := fixedKind
				if kind == "" {
					rawKind, _ := obj["kind"].(string)
					if strings.TrimSpace(rawKind) == "" {
						rawKind, _ = obj["tab"].(string)
					}
					var err error
					kind, err = parseInvoiceKind(rawKind)
					if err != nil {
						return nil, fmt.Errorf("%s: %w", name, err)
					}
				}
				fn, ok := c.App.GetItem[financeinvoices.GetInvoiceFunc]("finance_invoices", "services", "get_invoice")
				if !ok || fn == nil {
					return nil, errors.New("finance_invoices.services.get_invoice not available")
				}
				detail, err := fn(c.Context, kind, id)
				if err != nil {
					return nil, err
				}
				return invoiceDetailMap(detail, usersLib.Location(c.App, c.Context)), nil
			})
		})
	}

	const detailDocShape = `{ id, kind, status, state, number, created_at, updated_at, posted_at, cancelled_at, datetime, delivery_date, transacting_party_id, transacting_party, references, payment_reference, bank_account_id, bank_account, remarks, journal_id, journal_entry_id, posted_invoice_id, credit_note_id, cancelled_id, untaxed_total, tax_total, total, open_balance, tax_ids, taxes, lines }`
	const detailStatusStateDoc = `status is "Not Sent" | "Sent" | "Partially Paid" | "Paid"; state is "Quotation" | "Draft" | "Posted" | "Partial" | "Paid" | "Cancelled"`
	registerGetInvoice("get_invoice", `get_invoice({ kind, id }) -> `+detailDocShape+` // kind is "quotation" | "draft" | "posted" | "cancelled"; `+detailStatusStateDoc, "")
	registerGetInvoice("get_quotation", `get_quotation({ id }) -> `+detailDocShape+` // `+detailStatusStateDoc, financeinvoices.KindQuotation)
	registerGetInvoice("get_draft_invoice", `get_draft_invoice({ id }) -> `+detailDocShape+` // `+detailStatusStateDoc, financeinvoices.KindDraft)
	registerGetInvoice("get_posted_invoice", `get_posted_invoice({ id }) -> `+detailDocShape+` // `+detailStatusStateDoc, financeinvoices.KindPosted)
	registerGetInvoice("get_cancelled_invoice", `get_cancelled_invoice({ id }) -> `+detailDocShape+` // `+detailStatusStateDoc, financeinvoices.KindCancelled)
}

// installHITLBindings registers delete_quotation, delete_draft_invoice,
// post_draft_invoice, and confirm_reset_posted_invoice_to_draft when
// script_env.services.register_hitl is present.
func installHITLBindings(app *core.App) error {
	regHITL, ok := app.GetItem[scriptenv.RegisterHITLFunc]("script_env", "services", "register_hitl")
	if !ok || regHITL == nil {
		return nil
	}
	if err := regHITL(scriptenv.HITLBinding{
		Name:   "delete_quotation",
		Doc:    "delete_quotation({ id }) -> { deleted, id } // requires human approval",
		Format: invoiceHITLFormatter("delete_quotation", "Delete quotation", "var(--lariv-error,#ef4444)", financeinvoices.KindQuotation),
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			id, err := requirePositiveID("delete_quotation", args)
			if err != nil {
				return nil, err
			}
			fn, ok := a.GetItem[financeinvoices.DeleteQuotationFunc]("finance_invoices", "services", "delete_quotation")
			if !ok || fn == nil {
				return nil, errors.New("finance_invoices.services.delete_quotation not available")
			}
			if err := fn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	}); err != nil {
		return err
	}
	if err := regHITL(scriptenv.HITLBinding{
		Name:   "delete_draft_invoice",
		Doc:    "delete_draft_invoice({ id }) -> { deleted, id } // requires human approval",
		Format: invoiceHITLFormatter("delete_draft_invoice", "Delete draft invoice", "var(--lariv-error,#ef4444)", financeinvoices.KindDraft),
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			id, err := requirePositiveID("delete_draft_invoice", args)
			if err != nil {
				return nil, err
			}
			fn, ok := a.GetItem[financeinvoices.DeleteDraftInvoiceFunc]("finance_invoices", "services", "delete_draft")
			if !ok || fn == nil {
				return nil, errors.New("finance_invoices.services.delete_draft not available")
			}
			if err := fn(ctx, id); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "id": id}, nil
		},
	}); err != nil {
		return err
	}
	if err := regHITL(scriptenv.HITLBinding{
		Name:   "post_draft_invoice",
		Doc:    "post_draft_invoice({ id }) -> { posted_id } // requires human approval",
		Format: invoiceHITLFormatter("post_draft_invoice", "Post draft invoice", "var(--lariv-primary,#422ad5)", financeinvoices.KindDraft),
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			id, err := requirePositiveID("post_draft_invoice", args)
			if err != nil {
				return nil, err
			}
			fn, ok := a.GetItem[financeinvoices.PostDraftInvoiceFunc]("finance_invoices", "services", "post_draft")
			if !ok || fn == nil {
				return nil, errors.New("finance_invoices.services.post_draft not available")
			}
			postedID, err := fn(ctx, id)
			if err != nil {
				return nil, err
			}
			return map[string]any{"posted_id": postedID}, nil
		},
	}); err != nil {
		return err
	}
	return regHITL(scriptenv.HITLBinding{
		Name:   "confirm_reset_posted_invoice_to_draft",
		Doc:    "confirm_reset_posted_invoice_to_draft({ id }) -> { draft_id } // requires human approval",
		Format: invoiceHITLFormatter("confirm_reset_posted_invoice_to_draft", "Reset posted invoice to draft", "var(--lariv-warning,#d97706)", financeinvoices.KindPosted),
		Run: func(ctx context.Context, a *core.App, _ *int64, args []any) (any, error) {
			id, err := requirePositiveID("confirm_reset_posted_invoice_to_draft", args)
			if err != nil {
				return nil, err
			}
			fn, ok := a.GetItem[financeinvoices.ResetPostedInvoiceFunc]("finance_invoices", "services", "reset_posted_to_draft")
			if !ok || fn == nil {
				return nil, errors.New("finance_invoices.services.reset_posted_to_draft not available")
			}
			draftID, err := fn(ctx, id)
			if err != nil {
				return nil, err
			}
			return map[string]any{"draft_id": draftID}, nil
		},
	})
}

// parseInvoiceKind maps singular or plural tab/kind names (case-insensitive,
// whitespace-trimmed) to financeinvoices.DetailKind.
func parseInvoiceKind(raw string) (financeinvoices.DetailKind, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "quotation", "quotations":
		return financeinvoices.KindQuotation, nil
	case "draft", "drafts":
		return financeinvoices.KindDraft, nil
	case "posted":
		return financeinvoices.KindPosted, nil
	case "cancelled":
		return financeinvoices.KindCancelled, nil
	case "":
		return "", errors.New(`requires kind ("quotation", "draft", "posted", or "cancelled")`)
	default:
		return "", fmt.Errorf(`invalid kind %q (want "quotation", "draft", "posted", or "cancelled")`, raw)
	}
}

// invoiceSummaryMap converts an InvoiceSummary to a JSON-subset map with
// stringified totals, normalized references, RFC3339 datetime in loc, and
// YYYY-MM-DD delivery_date / due_date.
func invoiceSummaryMap(r financeinvoices.InvoiceSummary, loc *time.Location) map[string]any {
	return map[string]any{
		"id":                   r.ID,
		"kind":                 r.Kind,
		"number":               r.Number,
		"status":               r.Status,
		"transacting_party_id": r.TransactingPartyID,
		"datetime":             r.Datetime.In(loc).Format(time.RFC3339),
		"delivery_date":        formatOptDate(r.DeliveryDate),
		"due_date":             formatOptDate(r.DueDate),
		"references":           financecommon.NormalizeReferences(r.References),
		"payment_reference":    r.PaymentReference,
		"bank_account_id":      r.BankAccountID,
		"bank_account":         r.BankAccount,
		"remarks":              r.Remarks,
		"total":                r.Total.String(),
	}
}

// invoiceDetailMap converts an InvoiceDetail (including taxes and lines) to a
// JSON-subset map. Nil TaxIDs slices become empty []int64{} so Lua receives an
// empty table rather than nil.
func invoiceDetailMap(d financeinvoices.InvoiceDetail, loc *time.Location) map[string]any {
	taxes := make([]map[string]any, 0, len(d.Taxes))
	for _, t := range d.Taxes {
		taxes = append(taxes, invoiceTaxMap(t))
	}
	taxIDs := d.TaxIDs
	if taxIDs == nil {
		taxIDs = []int64{}
	}
	lines := make([]map[string]any, 0, len(d.Lines))
	for _, ln := range d.Lines {
		lTaxes := make([]map[string]any, 0, len(ln.Taxes))
		for _, t := range ln.Taxes {
			lTaxes = append(lTaxes, invoiceTaxMap(t))
		}
		lTaxIDs := ln.TaxIDs
		if lTaxIDs == nil {
			lTaxIDs = []int64{}
		}
		lines = append(lines, map[string]any{
			"id":                    ln.ID,
			"product_id":            ln.ProductID,
			"product_name":          ln.ProductName,
			"product_remarks":       ln.ProductRemarks,
			"hsn_code":              ln.HSNCode,
			"variable_types":        ln.VariableTypes,
			"sales_price_formula":   ln.SalesPriceFormula,
			"rate":                  ln.Rate.String(),
			"quantity":              ln.Quantity.String(),
			"qty_kind":              ln.QtyKind,
			"qty_unit":              ln.QtyUnit,
			"variable_values":       ln.VariableValues,
			"pre_tax_amount":        ln.PreTaxAmount.String(),
			"tax_amount":            ln.TaxAmount.String(),
			"post_tax_amount":       ln.PostTaxAmount.String(),
			"remarks":               ln.Remarks,
			"journal_entry_item_id": ln.JournalEntryItemID,
			"tax_ids":               lTaxIDs,
			"taxes":                 lTaxes,
		})
	}
	return map[string]any{
		"id":                   d.ID,
		"kind":                 string(d.Kind),
		"status":               d.Status,
		"state":                d.State,
		"number":               d.Number,
		"created_at":           formatOptTime(d.CreatedAt, loc),
		"updated_at":           formatOptTime(d.UpdatedAt, loc),
		"posted_at":            formatOptTime(d.PostedAt, loc),
		"cancelled_at":         formatOptTime(d.CancelledAt, loc),
		"datetime":             d.Datetime.In(loc).Format(time.RFC3339),
		"delivery_date":        formatOptDate(d.DeliveryDate),
		"transacting_party_id": d.TransactingPartyID,
		"transacting_party":    d.TransactingParty,
		"references":           financecommon.NormalizeReferences(d.References),
		"payment_reference":    d.PaymentReference,
		"bank_account_id":      d.BankAccountID,
		"bank_account":         d.BankAccount,
		"remarks":              d.Remarks,
		"journal_id":           d.JournalID,
		"journal_entry_id":     d.JournalEntryID,
		"posted_invoice_id":    d.PostedInvoiceID,
		"credit_note_id":       d.CreditNoteID,
		"cancelled_id":         d.CancelledID,
		"untaxed_total":        d.UntaxedTotal.String(),
		"tax_total":            d.TaxTotal.String(),
		"total":                d.Total.String(),
		"open_balance":         d.OpenBalance.String(),
		"tax_ids":              taxIDs,
		"taxes":                taxes,
		"lines":                lines,
	}
}

// invoiceTaxMap converts an InvoiceTaxDetail to a JSON-subset map with decimal fields stringified.
func invoiceTaxMap(t financeinvoices.InvoiceTaxDetail) map[string]any {
	return map[string]any{
		"id":         t.ID,
		"name":       t.Name,
		"percentage": t.Percentage.String(),
		"tax_type":   t.TaxType,
		"amount":     t.Amount.String(),
	}
}

// formatOptDate formats a non-nil date as YYYY-MM-DD without timezone conversion, returning nil for nil.
func formatOptDate(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}

// formatOptTime formats a non-nil timestamp as RFC3339 in loc, returning nil for nil.
func formatOptTime(t *time.Time, loc *time.Location) any {
	if t == nil {
		return nil
	}
	return t.In(loc).Format(time.RFC3339)
}

// requirePositiveID extracts a required positive integer "id" field from args[0].
func requirePositiveID(name string, args []any) (int64, error) {
	if len(args) == 0 {
		return 0, errors.New(name + " requires { id }")
	}
	obj, ok := args[0].(map[string]any)
	if !ok {
		return 0, errors.New(name + " requires an object argument")
	}
	id, ok := asInt64(obj["id"])
	if !ok || id <= 0 {
		return 0, errors.New(name + " requires a positive id")
	}
	return id, nil
}

// asInt64 converts int64, int, or float64 (truncating any fractional part) to int64.
func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	default:
		return 0, false
	}
}
