package lib

import (
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestPostedInvoicesWorkbookSheets(t *testing.T) {
	data, err := writePostedInvoicesWorkbook(
		[]exportInvoiceRow{{Number: "INV-1", Customer: "Acme", CustomerGSTIN: "27AAAAA0000A1Z5", Date: "2026-01-02", BeforeTaxesAmount: "1046.190000", Total: "1234.50000000000000000000"}},
		[]exportLineRow{{InvoiceNumber: "INV-1", Product: "Widget", HSN: "1234", Quantity: "2.500000", Rate: "50.123456", PreTax: "100.000000"}},
		2,
	)
	if err != nil {
		t.Fatalf("writePostedInvoicesWorkbook: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("workbook is empty")
	}

	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("open workbook: %v", err)
	}
	defer func() { _ = f.Close() }()

	sheets := f.GetSheetList()
	if len(sheets) != 2 || sheets[0] != "Invoices" || sheets[1] != "Lines" {
		t.Fatalf("unexpected sheets: %v", sheets)
	}
	for _, tc := range []struct{ sheet, cell, want string }{
		{"Invoices", "A1", "Number"},
		{"Invoices", "B1", "Transacting party"},
		{"Invoices", "C1", "Customer GSTIN"},
		{"Invoices", "D1", "Date"},
		{"Invoices", "J1", "Before Taxes Amount"},
		{"Invoices", "K1", "Total"},
		{"Invoices", "A2", "INV-1"},
		{"Invoices", "B2", "Acme"},
		{"Invoices", "C2", "27AAAAA0000A1Z5"},
		{"Invoices", "D2", "2026-01-02"},
		{"Invoices", "J2", "1,046.19"},
		{"Invoices", "K2", "1,234.50"},
		{"Lines", "A1", "Invoice Number"},
		{"Lines", "A2", "INV-1"},
		{"Lines", "B2", "Widget"},
		{"Lines", "D2", "2.500000"},
		{"Lines", "G2", "50.12"},
		{"Lines", "H2", "100.00"},
	} {
		got, err := f.GetCellValue(tc.sheet, tc.cell)
		if err != nil {
			t.Fatalf("GetCellValue(%q, %q): %v", tc.sheet, tc.cell, err)
		}
		if got != tc.want {
			t.Errorf("%s!%s = %q, want %q", tc.sheet, tc.cell, got, tc.want)
		}
	}
}

func TestPostedInvoicesWorkbookCurrencyPrecision(t *testing.T) {
	for _, tc := range []struct {
		name            string
		minorUnit       int
		beforeTaxes     string
		total           string
		rate            string
		preTax          string
		wantBeforeTaxes string
		wantTotal       string
		wantRate        string
		wantPre         string
	}{
		{"zero decimals (JPY)", 0, "1000.400000", "1234.600000", "50.000000", "100.400000", "1,000", "1,235", "50", "100"},
		{"two decimals (INR/USD)", 2, "84.746000", "100.0000000000", "50.126000", "100.5", "84.75", "100.00", "50.13", "100.50"},
		{"three decimals (KWD)", 3, "95.500000", "100.500000", "50.123456", "100", "95.500", "100.500", "50.123", "100.000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := writePostedInvoicesWorkbook(
				[]exportInvoiceRow{{Number: "INV-1", BeforeTaxesAmount: tc.beforeTaxes, Total: tc.total}},
				[]exportLineRow{{InvoiceNumber: "INV-1", Rate: tc.rate, PreTax: tc.preTax}},
				tc.minorUnit,
			)
			if err != nil {
				t.Fatalf("writePostedInvoicesWorkbook: %v", err)
			}
			f, err := excelize.OpenReader(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("open workbook: %v", err)
			}
			defer func() { _ = f.Close() }()

			for _, cell := range []struct{ sheet, addr, want string }{
				{"Invoices", "J2", tc.wantBeforeTaxes},
				{"Invoices", "K2", tc.wantTotal},
				{"Lines", "G2", tc.wantRate},
				{"Lines", "H2", tc.wantPre},
			} {
				got, err := f.GetCellValue(cell.sheet, cell.addr)
				if err != nil {
					t.Fatalf("GetCellValue(%s, %s): %v", cell.sheet, cell.addr, err)
				}
				if got != cell.want {
					t.Errorf("%s!%s = %q, want %q", cell.sheet, cell.addr, got, cell.want)
				}
			}
		})
	}
}
