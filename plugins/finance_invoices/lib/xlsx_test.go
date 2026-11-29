package lib

import (
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestPostedInvoicesWorkbookSheets(t *testing.T) {
	data, err := writePostedInvoicesWorkbook(
		[]exportInvoiceRow{{Number: "INV-1", Customer: "Acme", Date: "2026-01-02", Total: "100.00"}},
		[]exportLineRow{{InvoiceNumber: "INV-1", Product: "Widget", HSN: "1234", Quantity: "2", Rate: "50", PreTax: "100"}},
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
		{"Invoices", "A2", "INV-1"},
		{"Invoices", "B2", "Acme"},
		{"Lines", "A1", "Invoice Number"},
		{"Lines", "A2", "INV-1"},
		{"Lines", "B2", "Widget"},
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
