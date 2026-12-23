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
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestFinanceInvoicesScriptEnvAndHITLRegistration(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}

	dt := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
	deliv := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	due := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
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
				Status:             financeinvoices.StatusPartiallyPaid,
				TransactingPartyID: 7,
				Datetime:           dt,
				DeliveryDate:       &deliv,
				DueDate:            &due,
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
			Status:             financeinvoices.StatusPartiallyPaid,
			State:              "Partial",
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
			OpenBalance:        formula.DecimalFromInt(1180),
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
	docs := reg.BindingDocs()
	for _, doc := range docs {
		if strings.Contains(doc, "paid_amount") || strings.Contains(doc, "payments") {
			t.Fatalf("binding doc still references removed payment fields: %s", doc)
		}
		if strings.HasPrefix(doc, "search_invoices(") {
			if !strings.Contains(doc, "status") || !strings.Contains(doc, "due_date") || !strings.Contains(doc, "Partially Paid") {
				t.Fatalf("search_invoices doc missing status/due_date description: %s", doc)
			}
		}
		if strings.HasPrefix(doc, "get_") {
			if !strings.Contains(doc, "status, state") || !strings.Contains(doc, "status is ") || !strings.Contains(doc, "state is ") {
				t.Fatalf("get_* doc missing status/state description: %s", doc)
			}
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
	if row["number"] != "INV-1" || row["status"] != financeinvoices.StatusPartiallyPaid || row["delivery_date"] != "2026-12-05" || row["due_date"] != "2026-12-20" || row["payment_reference"] != "UTR-123" || row["bank_account"] != "HDFC •••• 1234" || row["remarks"] != "Urgent" || row["total"] != "1180" {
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
	if det["status"] != financeinvoices.StatusPartiallyPaid || det["state"] != "Partial" || det["transacting_party"] != "Acme Pvt Ltd" || det["open_balance"] != "1180" {
		t.Fatalf("unexpected detail: %#v", det)
	}
	if _, ok := det["paid_amount"]; ok {
		t.Fatalf("expected paid_amount to be removed from detail: %#v", det)
	}
	if _, ok := det["payments"]; ok {
		t.Fatalf("expected payments to be removed from detail: %#v", det)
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

	var deletedQuotationID int64
	app.SetItem(financeinvoices.DeleteQuotationFunc(func(_ context.Context, id int64) error {
		deletedQuotationID = id
		return nil
	}), "finance_invoices", "services", "delete_quotation")

	hitls := scriptenv.ListHITLBindings(app)
	var delQuotationBinding *scriptenv.HITLBinding
	for _, want := range []string{"delete_quotation", "delete_draft_invoice", "post_draft_invoice", "confirm_reset_posted_invoice_to_draft"} {
		found := false
		for i := range hitls {
			if hitls[i].Name == want {
				found = true
				if want == "delete_quotation" {
					delQuotationBinding = &hitls[i]
				}
				break
			}
		}
		if !found {
			t.Errorf("expected HITL binding %s", want)
		}
	}
	if delQuotationBinding != nil {
		out, err := delQuotationBinding.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(17)}})
		if err != nil {
			t.Fatalf("delete_quotation Run: %v", err)
		}
		if deletedQuotationID != 17 {
			t.Fatalf("deleted quotation id = %d, want 17", deletedQuotationID)
		}
		outMap, ok := out.(map[string]any)
		if !ok || outMap["deleted"] != true || outMap["id"] != int64(17) {
			t.Fatalf("unexpected delete_quotation output: %#v", out)
		}
		if _, err := delQuotationBinding.Run(context.Background(), app, nil, nil); err == nil || !strings.Contains(err.Error(), "requires { id }") {
			t.Fatalf("delete_quotation missing args err = %v, want requires { id }", err)
		}
	}
}
