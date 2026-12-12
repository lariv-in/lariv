package lib

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	financeinvoices "github.com/lariv-in/lariv/plugins/finance_invoices/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestFinanceInvoicesScriptEnvAndHITLRegistration(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}
	app.SetItem(llmassistant.RegisterHITLFunc(func(b llmassistant.HITLBinding) {
		llmassistant.RegisterHITL(app, b)
	}), "llm_assistant", "services", "register_hitl")

	dt := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
	deliv := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	bankID := int64(9)

	app.SetItem(financeinvoices.SearchInvoicesFunc(func(_ context.Context, tab, query string, limit int) ([]financeinvoices.InvoiceSummary, error) {
		if tab != "posted" || query != "INV-1" || limit != 5 {
			t.Fatalf("unexpected search args: tab=%q query=%q limit=%d", tab, query, limit)
		}
		return []financeinvoices.InvoiceSummary{
			{
				ID:                 42,
				Kind:               "posted",
				Number:             "INV-1",
				TransactingPartyID: 7,
				Datetime:           dt,
				DeliveryDate:       &deliv,
				References:         [][2]string{{"PO No.", "PO-99"}},
				PaymentReference:   "UTR-123",
				BankAccountID:      &bankID,
				BankAccount:        "HDFC •••• 1234",
				Remarks:            "Urgent",
				Total:              formula.DecimalFromInt(1180),
			},
		}, nil
	}), "finance_invoices", "services", "search_invoices")

	var gotKind financeinvoices.DetailKind
	var gotID int64
	app.SetItem(financeinvoices.GetInvoiceFunc(func(_ context.Context, kind financeinvoices.DetailKind, id int64) (financeinvoices.InvoiceDetail, error) {
		gotKind = kind
		gotID = id
		prodID := int64(3)
		hsn := int64(9983)
		jeID := int64(55)
		jeItemID := int64(88)
		journalID := int64(2)
		return financeinvoices.InvoiceDetail{
			ID:                 id,
			Kind:               kind,
			Status:             "Partial",
			Number:             "INV-1",
			CreatedAt:          &dt,
			UpdatedAt:          &dt,
			PostedAt:           &dt,
			Datetime:           dt,
			DeliveryDate:       &deliv,
			TransactingPartyID: 7,
			TransactingParty:   "Acme Pvt Ltd",
			References:         [][2]string{{"PO No.", "PO-99"}},
			PaymentReference:   "UTR-123",
			BankAccountID:      &bankID,
			BankAccount:        "HDFC •••• 1234",
			Remarks:            "Urgent",
			JournalID:          &journalID,
			JournalEntryID:     &jeID,
			UntaxedTotal:       formula.DecimalFromInt(1000),
			TaxTotal:           formula.DecimalFromInt(180),
			Total:              formula.DecimalFromInt(1180),
			PaidAmount:         formula.DecimalFromInt(500),
			OpenBalance:        formula.DecimalFromInt(680),
			TaxIDs:             []int64{},
			Lines: []financeinvoices.InvoiceLineDetail{
				{
					ID:                 10,
					ProductID:          &prodID,
					ProductName:        "Consulting",
					HSNCode:            &hsn,
					VariableTypes:      "{}",
					SalesPriceFormula:  "rate * qty",
					Rate:               formula.DecimalFromInt(500),
					Quantity:           formula.DecimalFromInt(2),
					QtyKind:            "quantity",
					QtyUnit:            "Number",
					VariableValues:     "{}",
					PreTaxAmount:       formula.DecimalFromInt(1000),
					TaxAmount:          formula.DecimalFromInt(180),
					PostTaxAmount:      formula.DecimalFromInt(1180),
					JournalEntryItemID: &jeItemID,
					TaxIDs:             []int64{4},
					Taxes: []financeinvoices.InvoiceTaxDetail{
						{ID: 4, Name: "GST 18%", Percentage: formula.DecimalFromInt(18), TaxType: "levied", Amount: formula.DecimalFromInt(180)},
					},
				},
			},
			Payments: []financeinvoices.InvoicePaymentDetail{
				{ID: 1, PaymentID: 12, Number: "PAY-1", Amount: formula.DecimalFromInt(500), Datetime: dt, IsFinal: false},
			},
		}, nil
	}), "finance_invoices", "services", "get_invoice")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}
	names := reg.AllNames()
	for _, want := range []string{"search_invoices", "get_invoice", "get_quotation", "get_draft_invoice", "get_posted_invoice", "get_cancelled_invoice"} {
		if !slices.Contains(names, want) {
			t.Fatalf("expected %s in script_env names: %v", want, names)
		}
	}

	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.search_invoices({ tab = "posted", query = "INV-1", limit = 5 })`,
		scriptenv.DefaultLimits,
	)
	if err != nil {
		t.Fatalf("search_invoices: %v", err)
	}
	resMap := res.(map[string]any)
	rows := resMap["results"].([]any)
	if len(rows) != 1 {
		t.Fatalf("search_invoices results len = %d, want 1", len(rows))
	}
	row := rows[0].(map[string]any)
	if row["number"] != "INV-1" || row["delivery_date"] != "2026-12-05" || row["payment_reference"] != "UTR-123" || row["bank_account"] != "HDFC •••• 1234" || row["remarks"] != "Urgent" || row["total"] != "1180" {
		t.Fatalf("unexpected search_invoices row: %#v", row)
	}
	refs := row["references"].([]any)
	if len(refs) != 1 || refs[0].([]any)[0] != "PO No." || refs[0].([]any)[1] != "PO-99" {
		t.Fatalf("unexpected references: %#v", refs)
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.get_invoice({ id = 42 })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "requires kind") {
		t.Fatalf("missing kind error = %v, want requires kind", err)
	}

	detRes, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.get_posted_invoice({ id = 42 })`,
		scriptenv.DefaultLimits,
	)
	if err != nil {
		t.Fatalf("get_posted_invoice: %v", err)
	}
	if gotKind != financeinvoices.KindPosted || gotID != 42 {
		t.Fatalf("got kind=%q id=%d, want posted 42", gotKind, gotID)
	}
	det := detRes.(map[string]any)
	if det["status"] != "Partial" || det["transacting_party"] != "Acme Pvt Ltd" || det["open_balance"] != "680" || det["paid_amount"] != "500" {
		t.Fatalf("unexpected detail: %#v", det)
	}
	lines := det["lines"].([]any)
	if len(lines) != 1 || lines[0].(map[string]any)["product_name"] != "Consulting" {
		t.Fatalf("unexpected lines: %#v", lines)
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.get_invoice({ kind = "quotations", id = 9 })`,
		scriptenv.DefaultLimits,
	); err != nil {
		t.Fatalf("get_invoice quotations: %v", err)
	}
	if gotKind != financeinvoices.KindQuotation || gotID != 9 {
		t.Fatalf("got kind=%q id=%d, want quotation 9", gotKind, gotID)
	}

	hitls := llmassistant.ListHITLBindings(app)
	for _, want := range []string{"delete_draft_invoice", "post_draft_invoice", "confirm_reset_posted_invoice_to_draft"} {
		found := false
		for _, h := range hitls {
			if h.Name == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected HITL binding %s", want)
		}
	}
}
