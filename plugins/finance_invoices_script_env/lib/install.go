package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// Install registers the invoice Lua bindings in script_env (search, detail,
// create_quotation, and create_draft_invoice) and the four HITL-gated invoice
// mutation bindings in script_env. Missing registrar services are silently
// skipped; a nil app returns an error.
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

// installScriptBindings registers search_invoices, get_invoice, the four
// kind-specific detail aliases, create_quotation, and create_draft_invoice
// when script_env.services.register_contextual is present.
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

	const createDocShape = `({ transacting_party_id, lines: [{ product_id?, product_name?, hsn_code?, rate, quantity, qty_kind?, qty_unit?, variable_values?, remarks?, tax_ids? }], datetime?, delivery_date?, number?, status?, references?, payment_reference?, bank_account_id?, remarks?, tax_ids?, payment_term?: [{ date_kind?, due_days?, due_date?, amount_kind?, amount_percentage?, amount? }] }) -> { id } // status is "Not Sent" | "Sent" | "Paid" (default "Not Sent")`
	regCtx("create_quotation", "create_quotation"+createDocShape, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			in, err := parseInvoiceInput(c.Context, c.App, "create_quotation", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[financeinvoices.CreateQuotationFunc]("finance_invoices", "services", "create_quotation")
			if !ok || fn == nil {
				return nil, errors.New("finance_invoices.services.create_quotation not available")
			}
			id, err := fn(c.Context, in)
			if err != nil {
				return nil, err
			}
			return map[string]any{"id": id}, nil
		})
	})
	regCtx("create_draft_invoice", "create_draft_invoice"+createDocShape, func(_ scriptenv.Ctx) scriptenv.Binding {
		return scriptenv.Func(func(c scriptenv.Ctx, args ...any) (any, error) {
			in, err := parseInvoiceInput(c.Context, c.App, "create_draft_invoice", args)
			if err != nil {
				return nil, err
			}
			fn, ok := c.App.GetItem[financeinvoices.CreateDraftInvoiceFunc]("finance_invoices", "services", "create_draft")
			if !ok || fn == nil {
				return nil, errors.New("finance_invoices.services.create_draft not available")
			}
			id, err := fn(c.Context, in)
			if err != nil {
				return nil, err
			}
			return map[string]any{"id": id}, nil
		})
	})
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

// parseInvoiceInput validates and converts args[0] into a financeinvoices.InvoiceInput
// suitable for create_quotation or create_draft_invoice.
func parseInvoiceInput(ctx context.Context, app *core.App, name string, args []any) (financeinvoices.InvoiceInput, error) {
	if len(args) == 0 || args[0] == nil {
		return financeinvoices.InvoiceInput{}, errors.New(name + " requires an object argument")
	}
	obj, ok := args[0].(map[string]any)
	if !ok {
		return financeinvoices.InvoiceInput{}, errors.New(name + " requires an object argument")
	}
	partyID, ok := parseStrictInt64(obj["transacting_party_id"])
	if !ok || partyID <= 0 {
		return financeinvoices.InvoiceInput{}, errors.New(name + " requires a positive transacting_party_id")
	}
	loc := usersLib.Location(app, ctx)
	dt := time.Now().UTC()
	if present, rawDT, err := financecommon.PrefOptString(obj, "datetime"); err != nil {
		return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: %w", name, err)
	} else if present && strings.TrimSpace(rawDT) != "" {
		parsed, err := financecommon.ParseDatetime(rawDT, loc)
		if err != nil {
			return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: %w", name, err)
		}
		dt = parsed
	}
	var delivDate *time.Time
	if present, rawDeliv, err := financecommon.PrefOptString(obj, "delivery_date"); err != nil {
		return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: %w", name, err)
	} else if present && strings.TrimSpace(rawDeliv) != "" {
		parsed, err := financecommon.ParseOptionalDate(rawDeliv)
		if err != nil {
			return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: delivery_date: %w", name, err)
		}
		delivDate = parsed
	}
	_, number, err := financecommon.PrefOptString(obj, "number")
	if err != nil {
		return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: %w", name, err)
	}
	_, rawStatus, err := financecommon.PrefOptString(obj, "status")
	if err != nil {
		return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: %w", name, err)
	}
	status, err := parseUnpostedStatus(rawStatus)
	if err != nil {
		return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: %w", name, err)
	}
	var refs [][2]string
	if rawRefs, exists := obj["references"]; exists && rawRefs != nil {
		if m, ok := rawRefs.(map[string]any); ok && len(m) == 0 {
			refs = [][2]string{}
		} else {
			parsed, err := financecommon.PrefParseReferences(rawRefs)
			if err != nil {
				return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: references: %w", name, err)
			}
			refs = parsed
		}
	}
	_, paymentRef, err := financecommon.PrefOptString(obj, "payment_reference")
	if err != nil {
		return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: %w", name, err)
	}
	_, bankAccountID, err := financecommon.PrefOptPositiveInt64(obj, "bank_account_id")
	if err != nil {
		return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: %w", name, err)
	}
	_, remarks, err := financecommon.PrefOptString(obj, "remarks")
	if err != nil {
		return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: %w", name, err)
	}
	taxIDs, err := parsePositiveIDSlice(obj["tax_ids"], "tax_ids")
	if err != nil {
		return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: %w", name, err)
	}
	lines, err := parseInvoiceLines(obj["lines"])
	if err != nil {
		return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: %w", name, err)
	}
	paymentTerm, err := parsePaymentTermLines(obj["payment_term"])
	if err != nil {
		return financeinvoices.InvoiceInput{}, fmt.Errorf("%s: %w", name, err)
	}
	return financeinvoices.InvoiceInput{
		TransactingPartyID: partyID,
		Datetime:           dt,
		DeliveryDate:       delivDate,
		Number:             strings.TrimSpace(number),
		Status:             status,
		References:         refs,
		PaymentReference:   strings.TrimSpace(paymentRef),
		BankAccountID:      bankAccountID,
		Remarks:            strings.TrimSpace(remarks),
		TaxIDs:             taxIDs,
		Lines:              lines,
		PaymentTerm:        paymentTerm,
	}, nil
}

func parseUnpostedStatus(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "not sent", "not-sent":
		return financeinvoices.StatusNotSent, nil
	case "sent":
		return financeinvoices.StatusSent, nil
	case "paid":
		return financeinvoices.StatusPaid, nil
	default:
		return "", fmt.Errorf(`invalid status %q (want "Not Sent", "Sent", or "Paid")`, raw)
	}
}

func parseInvoiceLines(raw any) ([]financeinvoices.LineInput, error) {
	if raw == nil {
		return nil, errors.New("at least one line is required")
	}
	items, ok := raw.([]any)
	if !ok || len(items) == 0 {
		return nil, errors.New("lines must be a non-empty array")
	}
	out := make([]financeinvoices.LineInput, 0, len(items))
	for i, item := range items {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			return nil, fmt.Errorf("lines[%d] must be an object", i)
		}
		_, prodIDPtr, err := financecommon.PrefOptPositiveInt64(m, "product_id")
		if err != nil {
			return nil, fmt.Errorf("lines[%d].%w", i, err)
		}
		var prodID int64
		if prodIDPtr != nil {
			prodID = *prodIDPtr
		}
		_, prodName, err := financecommon.PrefOptString(m, "product_name")
		if err != nil {
			return nil, fmt.Errorf("lines[%d].%w", i, err)
		}
		prodName = strings.TrimSpace(prodName)
		if prodID == 0 && prodName == "" {
			return nil, fmt.Errorf("lines[%d] requires product_id or product_name", i)
		}
		_, hsnCode, err := financecommon.PrefOptPositiveInt64(m, "hsn_code")
		if err != nil {
			return nil, fmt.Errorf("lines[%d].%w", i, err)
		}
		rawRate, hasRate := m["rate"]
		if !hasRate || rawRate == nil {
			return nil, fmt.Errorf("lines[%d] requires rate", i)
		}
		rate, err := parseDecimal(rawRate)
		if err != nil || rate.Sign() < 0 {
			return nil, fmt.Errorf("lines[%d].rate must be a non-negative number or decimal string", i)
		}
		rawQty, hasQty := m["quantity"]
		if !hasQty || rawQty == nil {
			return nil, fmt.Errorf("lines[%d] requires quantity", i)
		}
		qty, err := parseDecimal(rawQty)
		if err != nil || qty.Sign() <= 0 {
			return nil, fmt.Errorf("lines[%d].quantity must be a positive number or decimal string", i)
		}
		_, qtyKind, err := financecommon.PrefOptString(m, "qty_kind")
		if err != nil {
			return nil, fmt.Errorf("lines[%d].%w", i, err)
		}
		_, qtyUnit, err := financecommon.PrefOptString(m, "qty_unit")
		if err != nil {
			return nil, fmt.Errorf("lines[%d].%w", i, err)
		}
		varValues, err := parseVariableValues(m["variable_values"])
		if err != nil {
			return nil, fmt.Errorf("lines[%d].variable_values: %w", i, err)
		}
		_, remarks, err := financecommon.PrefOptString(m, "remarks")
		if err != nil {
			return nil, fmt.Errorf("lines[%d].%w", i, err)
		}
		taxIDs, err := parsePositiveIDSlice(m["tax_ids"], fmt.Sprintf("lines[%d].tax_ids", i))
		if err != nil {
			return nil, err
		}
		out = append(out, financeinvoices.LineInput{
			ProductID:      prodID,
			ProductName:    prodName,
			HSNCode:        hsnCode,
			Rate:           rate,
			Quantity:       qty,
			QtyKind:        strings.TrimSpace(qtyKind),
			QtyUnit:        strings.TrimSpace(qtyUnit),
			VariableValues: varValues,
			Remarks:        strings.TrimSpace(remarks),
			TaxIDs:         taxIDs,
		})
	}
	return out, nil
}

func parsePaymentTermLines(raw any) ([]financeinvoices.PaymentTermLineInput, error) {
	if raw == nil {
		return nil, nil
	}
	if m, ok := raw.(map[string]any); ok && len(m) == 0 {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errors.New("payment_term must be an array")
	}
	if len(items) == 0 {
		return nil, nil
	}
	out := make([]financeinvoices.PaymentTermLineInput, 0, len(items))
	for i, item := range items {
		m, ok := item.(map[string]any)
		if !ok || m == nil {
			return nil, fmt.Errorf("payment_term[%d] must be an object", i)
		}
		_, dateKind, err := financecommon.PrefOptString(m, "date_kind")
		if err != nil {
			return nil, fmt.Errorf("payment_term[%d].%w", i, err)
		}
		dateKind = strings.ToLower(strings.TrimSpace(dateKind))
		if dateKind == "" {
			dateKind = "relative"
		}
		if dateKind != "relative" && dateKind != "absolute" {
			return nil, fmt.Errorf("payment_term[%d].date_kind must be relative or absolute", i)
		}
		_, amountKind, err := financecommon.PrefOptString(m, "amount_kind")
		if err != nil {
			return nil, fmt.Errorf("payment_term[%d].%w", i, err)
		}
		amountKind = strings.ToLower(strings.TrimSpace(amountKind))
		if amountKind == "" {
			amountKind = "percentage"
		}
		if amountKind != "percentage" && amountKind != "absolute" {
			return nil, fmt.Errorf("payment_term[%d].amount_kind must be percentage or absolute", i)
		}
		ln := financeinvoices.PaymentTermLineInput{
			DateKind:   dateKind,
			AmountKind: amountKind,
		}
		if dateKind == "absolute" {
			_, dueDate, err := financecommon.PrefOptString(m, "due_date")
			if err != nil {
				return nil, fmt.Errorf("payment_term[%d].%w", i, err)
			}
			dueDate = strings.TrimSpace(dueDate)
			if _, err := time.Parse("2006-01-02", dueDate); err != nil {
				return nil, fmt.Errorf("payment_term[%d].due_date must be YYYY-MM-DD", i)
			}
			ln.DueDate = dueDate
		} else {
			days, err := parseNonNegInt64(m["due_days"])
			if err != nil {
				return nil, fmt.Errorf("payment_term[%d].due_days must be a non-negative integer", i)
			}
			ln.DueDays = strconv.FormatInt(days, 10)
		}
		if amountKind == "percentage" {
			rawPct, exists := m["amount_percentage"]
			if !exists || rawPct == nil {
				return nil, fmt.Errorf("payment_term[%d].amount_percentage is required", i)
			}
			pct, err := parseDecimal(rawPct)
			if err != nil || pct.Sign() < 0 {
				return nil, fmt.Errorf("payment_term[%d].amount_percentage must be a non-negative number", i)
			}
			ln.AmountPercentage = pct.String()
		} else {
			rawAmt, exists := m["amount"]
			if !exists || rawAmt == nil {
				return nil, fmt.Errorf("payment_term[%d].amount is required", i)
			}
			amt, err := parseDecimal(rawAmt)
			if err != nil || amt.Sign() < 0 {
				return nil, fmt.Errorf("payment_term[%d].amount must be a non-negative number", i)
			}
			ln.Amount = amt.String()
		}
		out = append(out, ln)
	}
	return out, nil
}

func parsePositiveIDSlice(raw any, field string) ([]int64, error) {
	if raw == nil {
		return nil, nil
	}
	switch v := raw.(type) {
	case []int64:
		out := make([]int64, 0, len(v))
		for i, id := range v {
			if id <= 0 {
				return nil, fmt.Errorf("%s[%d] must be a positive integer", field, i)
			}
			out = append(out, id)
		}
		return out, nil
	case []any:
		out := make([]int64, 0, len(v))
		for i, item := range v {
			id, ok := parseStrictInt64(item)
			if !ok || id <= 0 {
				return nil, fmt.Errorf("%s[%d] must be a positive integer", field, i)
			}
			out = append(out, id)
		}
		return out, nil
	case map[string]any:
		if len(v) == 0 {
			return nil, nil
		}
		return nil, fmt.Errorf("%s must be an array of positive integers", field)
	default:
		return nil, fmt.Errorf("%s must be an array of positive integers", field)
	}
}

func parseVariableValues(raw any) (string, error) {
	switch v := raw.(type) {
	case nil:
		return "{}", nil
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return "{}", nil
		}
		if !json.Valid([]byte(s)) {
			return "", errors.New("must be valid JSON")
		}
		return s, nil
	case map[string]any:
		b, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		return string(b), nil
	default:
		return "", errors.New("must be a JSON string or object")
	}
}

func parseDecimal(v any) (formula.Decimal, error) {
	switch d := v.(type) {
	case string:
		return formula.ParseDecimal(strings.TrimSpace(d))
	case int64:
		return formula.DecimalFromInt(d), nil
	case int:
		return formula.DecimalFromInt(int64(d)), nil
	case float64:
		if math.IsNaN(d) || math.IsInf(d, 0) {
			return formula.Zero, fmt.Errorf("invalid number %v", d)
		}
		return formula.ParseDecimal(strconv.FormatFloat(d, 'f', -1, 64))
	default:
		return formula.Zero, fmt.Errorf("expected number or decimal string, got %T", v)
	}
}

func parseStrictInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n || n < math.MinInt64 || n > float64(math.MaxInt64) {
			return 0, false
		}
		return int64(n), true
	default:
		return 0, false
	}
}

func parseNonNegInt64(v any) (int64, error) {
	switch n := v.(type) {
	case string:
		s := strings.TrimSpace(n)
		if s == "" {
			return 0, errors.New("blank")
		}
		parsed, err := strconv.ParseInt(s, 10, 64)
		if err != nil || parsed < 0 {
			return 0, errors.New("invalid non-negative integer")
		}
		return parsed, nil
	default:
		parsed, ok := parseStrictInt64(v)
		if !ok || parsed < 0 {
			return 0, errors.New("invalid non-negative integer")
		}
		return parsed, nil
	}
}
