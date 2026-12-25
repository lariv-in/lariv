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
	for _, want := range []string{"search_invoices", "get_invoice", "get_quotation", "get_draft_invoice", "get_posted_invoice", "get_cancelled_invoice", "create_quotation", "create_draft_invoice"} {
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

func TestCreateQuotationAndDraftInvoiceBindings(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}
	for _, b := range scriptenv.ListHITLBindings(app) {
		if b.Name == "create_quotation" || b.Name == "create_draft_invoice" {
			t.Fatalf("expected %s to be a regular script binding, not HITL", b.Name)
		}
	}

	var gotQuotation financeinvoices.InvoiceInput
	app.SetItem(financeinvoices.CreateQuotationFunc(func(_ context.Context, in financeinvoices.InvoiceInput) (int64, error) {
		gotQuotation = in
		return 101, nil
	}), "finance_invoices", "services", "create_quotation")

	var gotDraft financeinvoices.InvoiceInput
	app.SetItem(financeinvoices.CreateDraftInvoiceFunc(func(_ context.Context, in financeinvoices.InvoiceInput) (int64, error) {
		gotDraft = in
		return 202, nil
	}), "finance_invoices", "services", "create_draft")

	ctx := scriptenv.Ctx{Context: context.Background(), App: app}

	qRes, err := scriptenv.Run(ctx, reg, `return lariv.create_quotation({
		transacting_party_id = 7,
		datetime = "2026-12-01T10:30:00Z",
		delivery_date = "2026-12-10",
		number = "QT/2026/1",
		status = "sent",
		references = { { "PO No.", "PO-42" } },
		payment_reference = "REF-1",
		bank_account_id = 3,
		remarks = "Quote VIP",
		tax_ids = { 9 },
		payment_term = {
			{ date_kind = "relative", due_days = 15, amount_kind = "percentage", amount_percentage = "50" },
			{ date_kind = "absolute", due_date = "2026-12-31", amount_kind = "absolute", amount = 250.5 },
		},
		lines = {
			{
				product_id = 5,
				product_name = "Consulting",
				hsn_code = 9983,
				rate = "1000.25",
				quantity = 2,
				qty_kind = "quantity",
				qty_unit = "Number",
				variable_values = { tier = "pro" },
				remarks = "Phase 1",
				tax_ids = { 4 },
			},
			{
				product_name = "Setup & Onboarding",
				rate = 0,
				quantity = "1.5",
				variable_values = '{"note":"ok"}',
			},
		},
	})`, scriptenv.DefaultLimits)
	if err != nil {
		t.Fatalf("create_quotation: %v", err)
	}
	if outMap, ok := qRes.(map[string]any); !ok || outMap["id"] != int64(101) {
		t.Fatalf("create_quotation output = %#v, want map[id:101]", qRes)
	}
	if gotQuotation.TransactingPartyID != 7 || gotQuotation.Number != "QT/2026/1" || gotQuotation.Status != financeinvoices.StatusSent {
		t.Fatalf("unexpected quotation header: %+v", gotQuotation)
	}
	if gotQuotation.DeliveryDate == nil || gotQuotation.DeliveryDate.Format("2006-01-02") != "2026-12-10" {
		t.Fatalf("unexpected delivery_date: %+v", gotQuotation.DeliveryDate)
	}
	if gotQuotation.BankAccountID == nil || *gotQuotation.BankAccountID != 3 {
		t.Fatalf("unexpected bank_account_id: %+v", gotQuotation.BankAccountID)
	}
	if !slices.Equal(gotQuotation.TaxIDs, []int64{9}) || len(gotQuotation.References) != 1 || gotQuotation.References[0] != [2]string{"PO No.", "PO-42"} {
		t.Fatalf("unexpected tax_ids/references: %+v %+v", gotQuotation.TaxIDs, gotQuotation.References)
	}
	if len(gotQuotation.Lines) != 2 || gotQuotation.Lines[0].HSNCode == nil || *gotQuotation.Lines[0].HSNCode != 9983 || !slices.Equal(gotQuotation.Lines[0].TaxIDs, []int64{4}) {
		t.Fatalf("unexpected lines: %+v", gotQuotation.Lines)
	}
	if gotQuotation.Lines[0].Rate.String() != "1000.25" || gotQuotation.Lines[0].Quantity.String() != "2" || gotQuotation.Lines[0].VariableValues != `{"tier":"pro"}` {
		t.Fatalf("unexpected line[0]: %+v", gotQuotation.Lines[0])
	}
	if gotQuotation.Lines[1].ProductID != 0 || gotQuotation.Lines[1].ProductName != "Setup & Onboarding" || gotQuotation.Lines[1].Rate.String() != "0" || gotQuotation.Lines[1].Quantity.String() != "1.5" {
		t.Fatalf("unexpected line[1]: %+v", gotQuotation.Lines[1])
	}
	if len(gotQuotation.PaymentTerm) != 2 || gotQuotation.PaymentTerm[0].DueDays != "15" || gotQuotation.PaymentTerm[1].Amount != "250.5" {
		t.Fatalf("unexpected payment_term: %+v", gotQuotation.PaymentTerm)
	}

	// Minimal draft invoice with empty Lua tables.
	dRes, err := scriptenv.Run(ctx, reg, `return lariv.create_draft_invoice({
		transacting_party_id = 12,
		tax_ids = {},
		references = {},
		payment_term = {},
		lines = {
			{
				product_name = "Design",
				rate = 500,
				quantity = 3,
				tax_ids = {},
			},
		},
	})`, scriptenv.DefaultLimits)
	if err != nil {
		t.Fatalf("create_draft_invoice: %v", err)
	}
	if outMap, ok := dRes.(map[string]any); !ok || outMap["id"] != int64(202) {
		t.Fatalf("create_draft_invoice output = %#v, want map[id:202]", dRes)
	}
	if gotDraft.Status != financeinvoices.StatusNotSent || gotDraft.Datetime.IsZero() {
		t.Fatalf("unexpected draft defaults: status=%q dt=%v", gotDraft.Status, gotDraft.Datetime)
	}
	if gotDraft.Lines[0].VariableValues != "{}" {
		t.Fatalf("expected default variable_values '{}', got %q", gotDraft.Lines[0].VariableValues)
	}

	// Validation errors.
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"missing args", `return lariv.create_draft_invoice()`, "requires an object argument"},
		{"non-object", `return lariv.create_draft_invoice("bad")`, "requires an object argument"},
		{"missing party", `return lariv.create_draft_invoice({ lines = { { product_name = "X", rate = 1, quantity = 1 } } })`, "positive transacting_party_id"},
		{"fractional party", `return lariv.create_draft_invoice({ transacting_party_id = 1.5, lines = { { product_name = "X", rate = 1, quantity = 1 } } })`, "positive transacting_party_id"},
		{"empty lines", `return lariv.create_draft_invoice({ transacting_party_id = 1, lines = {} })`, "non-empty array"},
		{"line missing product", `return lariv.create_draft_invoice({ transacting_party_id = 1, lines = { { rate = 1, quantity = 1 } } })`, "product_id or product_name"},
		{"negative rate", `return lariv.create_draft_invoice({ transacting_party_id = 1, lines = { { product_name = "X", rate = -1, quantity = 1 } } })`, "non-negative"},
		{"zero qty", `return lariv.create_draft_invoice({ transacting_party_id = 1, lines = { { product_name = "X", rate = 1, quantity = 0 } } })`, "positive"},
		{"invalid status", `return lariv.create_draft_invoice({ transacting_party_id = 1, status = "Partially Paid", lines = { { product_name = "X", rate = 1, quantity = 1 } } })`, "invalid status"},
		{"invalid delivery date", `return lariv.create_draft_invoice({ transacting_party_id = 1, delivery_date = "12-01-2026", lines = { { product_name = "X", rate = 1, quantity = 1 } } })`, "delivery_date"},
		{"invalid datetime", `return lariv.create_draft_invoice({ transacting_party_id = 1, datetime = "not-a-date", lines = { { product_name = "X", rate = 1, quantity = 1 } } })`, "invalid date/time"},
		{"invalid tax id", `return lariv.create_draft_invoice({ transacting_party_id = 1, tax_ids = { 0 }, lines = { { product_name = "X", rate = 1, quantity = 1 } } })`, "tax_ids[0]"},
		{"invalid payment term", `return lariv.create_draft_invoice({ transacting_party_id = 1, payment_term = { { date_kind = "absolute", due_date = "bad", amount_kind = "percentage", amount_percentage = 100 } }, lines = { { product_name = "X", rate = 1, quantity = 1 } } })`, "due_date"},
		{"invalid variable values", `return lariv.create_draft_invoice({ transacting_party_id = 1, lines = { { product_name = "X", rate = 1, quantity = 1, variable_values = "{bad" } } })`, "valid JSON"},
	}
	for _, tc := range cases {
		if _, err := scriptenv.Run(ctx, reg, tc.src, scriptenv.DefaultLimits); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got err=%v, want substring %q", tc.name, err, tc.want)
		}
	}

	// Missing service error.
	emptyApp := &core.App{}
	_ = scriptenv.Install(emptyApp)
	_ = Install(emptyApp)
	emptyReg, _ := emptyApp.GetItem[*scriptenv.Registry]("script_env", "registry")
	emptyCtx := scriptenv.Ctx{Context: context.Background(), App: emptyApp}
	if _, err := scriptenv.Run(emptyCtx, emptyReg, `return lariv.create_quotation({ transacting_party_id = 1, lines = { { product_name = "X", rate = 1, quantity = 1 } } })`, scriptenv.DefaultLimits); err == nil || !strings.Contains(err.Error(), "create_quotation not available") {
		t.Fatalf("missing service err = %v, want not available", err)
	}
	if _, err := scriptenv.Run(emptyCtx, emptyReg, `return lariv.create_draft_invoice({ transacting_party_id = 1, lines = { { product_name = "X", rate = 1, quantity = 1 } } })`, scriptenv.DefaultLimits); err == nil || !strings.Contains(err.Error(), "create_draft not available") {
		t.Fatalf("missing service err = %v, want not available", err)
	}
}
