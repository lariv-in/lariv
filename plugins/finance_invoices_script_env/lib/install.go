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
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func Install(app *core.App) error {
	if app == nil {
		return errors.New("app is nil")
	}
	installScriptBindings(app)
	installHITLBindings(app)
	return nil
}

func installScriptBindings(app *core.App) {
	regCtx, ok := app.GetItem[scriptenv.RegisterContextualFunc]("script_env", "services", "register_contextual")
	if !ok || regCtx == nil {
		return
	}

	regCtx("search_invoices", `search_invoices({ tab?, query?, limit? }) -> { results: [{ id, kind, number, transacting_party_id, datetime, delivery_date, references, payment_reference, bank_account_id, bank_account, remarks, total }] } // tab is "quotations" | "drafts" | "posted" | "cancelled" (default "drafts")`, func(_ scriptenv.Ctx) scriptenv.Binding {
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

	const detailDocShape = `{ id, kind, status, number, created_at, updated_at, posted_at, cancelled_at, datetime, delivery_date, transacting_party_id, transacting_party, references, payment_reference, bank_account_id, bank_account, remarks, journal_id, journal_entry_id, posted_invoice_id, credit_note_id, cancelled_id, untaxed_total, tax_total, total, paid_amount, open_balance, tax_ids, taxes, lines, payments }`
	registerGetInvoice("get_invoice", `get_invoice({ kind, id }) -> `+detailDocShape+` // kind is "quotation" | "draft" | "posted" | "cancelled"`, "")
	registerGetInvoice("get_quotation", `get_quotation({ id }) -> `+detailDocShape, financeinvoices.KindQuotation)
	registerGetInvoice("get_draft_invoice", `get_draft_invoice({ id }) -> `+detailDocShape, financeinvoices.KindDraft)
	registerGetInvoice("get_posted_invoice", `get_posted_invoice({ id }) -> `+detailDocShape, financeinvoices.KindPosted)
	registerGetInvoice("get_cancelled_invoice", `get_cancelled_invoice({ id }) -> `+detailDocShape, financeinvoices.KindCancelled)
}

func installHITLBindings(app *core.App) {
	regHITL, ok := app.GetItem[llmassistant.RegisterHITLFunc]("llm_assistant", "services", "register_hitl")
	if !ok || regHITL == nil {
		return
	}
	regHITL(llmassistant.HITLBinding{
		Name: "delete_draft_invoice",
		Doc:  "delete_draft_invoice({ id }) -> { deleted, id } // requires human approval",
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
	})
	regHITL(llmassistant.HITLBinding{
		Name: "post_draft_invoice",
		Doc:  "post_draft_invoice({ id }) -> { posted_id } // requires human approval",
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
	})
	regHITL(llmassistant.HITLBinding{
		Name: "confirm_reset_posted_invoice_to_draft",
		Doc:  "confirm_reset_posted_invoice_to_draft({ id }) -> { draft_id } // requires human approval",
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

func invoiceSummaryMap(r financeinvoices.InvoiceSummary, loc *time.Location) map[string]any {
	return map[string]any{
		"id":                   r.ID,
		"kind":                 r.Kind,
		"number":               r.Number,
		"transacting_party_id": r.TransactingPartyID,
		"datetime":             r.Datetime.In(loc).Format(time.RFC3339),
		"delivery_date":        formatOptDate(r.DeliveryDate),
		"references":           financecommon.NormalizeReferences(r.References),
		"payment_reference":    r.PaymentReference,
		"bank_account_id":      r.BankAccountID,
		"bank_account":         r.BankAccount,
		"remarks":              r.Remarks,
		"total":                r.Total.String(),
	}
}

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
	payments := make([]map[string]any, 0, len(d.Payments))
	for _, p := range d.Payments {
		payments = append(payments, map[string]any{
			"id":         p.ID,
			"payment_id": p.PaymentID,
			"number":     p.Number,
			"amount":     p.Amount.String(),
			"datetime":   p.Datetime.In(loc).Format(time.RFC3339),
			"is_final":   p.IsFinal,
		})
	}
	return map[string]any{
		"id":                   d.ID,
		"kind":                 string(d.Kind),
		"status":               d.Status,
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
		"paid_amount":          d.PaidAmount.String(),
		"open_balance":         d.OpenBalance.String(),
		"tax_ids":              taxIDs,
		"taxes":                taxes,
		"lines":                lines,
		"payments":             payments,
	}
}

func invoiceTaxMap(t financeinvoices.InvoiceTaxDetail) map[string]any {
	return map[string]any{
		"id":         t.ID,
		"name":       t.Name,
		"percentage": t.Percentage.String(),
		"tax_type":   t.TaxType,
		"amount":     t.Amount.String(),
	}
}

func formatOptDate(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}

func formatOptTime(t *time.Time, loc *time.Location) any {
	if t == nil {
		return nil
	}
	return t.In(loc).Format(time.RFC3339)
}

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
