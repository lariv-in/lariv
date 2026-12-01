package lib

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	"github.com/xuri/excelize/v2"
)

func dec(t *testing.T, s string) formula.Decimal {
	t.Helper()
	d, err := formula.ParseDecimal(s)
	if err != nil {
		t.Fatalf("ParseDecimal(%q): %v", s, err)
	}
	return d
}

func entry(number string, day int, kind StatementKind, amount formula.Decimal) StatementEntry {
	return StatementEntry{Number: number, Date: time.Date(2026, 5, day, 0, 0, 0, 0, time.UTC), Kind: kind, Amount: amount}
}

func TestStatementTotalsSubtractPaymentsFromInvoices(t *testing.T) {
	totals := statementTotals([]StatementEntry{
		entry("INV-1", 1, StatementInvoice, dec(t, "100.50")),
		entry("PAY-1", 1, StatementPayment, dec(t, "40.25")),
		entry("INV-2", 1, StatementInvoice, dec(t, "10")),
	})
	if totals.Invoices.FormatFixed(2) != "110.50" || totals.Payments.FormatFixed(2) != "40.25" || totals.Net.FormatFixed(2) != "70.25" {
		t.Fatalf("totals = %+v", totals)
	}
}

func TestEmptyStatementTotalsAreZero(t *testing.T) {
	totals := statementTotals(nil)
	if !totals.Invoices.IsZero() || !totals.Payments.IsZero() || !totals.Net.IsZero() {
		t.Fatalf("totals = %+v", totals)
	}
}

func TestHeaderRowsSkipEmptyDetails(t *testing.T) {
	rows := headerRows(partyHeader{Name: "Acme", Kind: "Company", Address: "1 Road, Pune", Email: "a@acme.test", GSTIN: "27AAAAA0000A1Z5"}, "05/11/2026 15:11:00")
	var labels []string
	for _, r := range rows {
		labels = append(labels, r[0])
	}
	if got := strings.Join(labels, ","); got != "Customer,Kind,Address,Email,GSTIN,Generated at" {
		t.Fatalf("labels = %s", got)
	}
	if rows[0][1] != "Acme" || rows[len(rows)-1][1] != "05/11/2026 15:11:00" {
		t.Fatalf("rows = %v", rows)
	}
}

func TestEntriesSortByDateThenInvoiceBeforePayment(t *testing.T) {
	entries := []StatementEntry{
		entry("INV-2", 2, StatementInvoice, formula.Zero),
		entry("4", 1, StatementPayment, formula.Zero),
		entry("INV-1", 1, StatementInvoice, formula.Zero),
	}
	sortEntries(entries)
	var nums []string
	for _, e := range entries {
		nums = append(nums, e.Number)
	}
	if got := strings.Join(nums, ","); got != "INV-1,4,INV-2" {
		t.Fatalf("order = %s", got)
	}
}

func TestAmountNumFormatAndFilename(t *testing.T) {
	for minor, want := range map[int]string{0: "#,##0", 2: "#,##0.00", 3: "#,##0.000", 9: "#,##0.000000", -1: "#,##0"} {
		if got := amountNumFormat(minor); got != want {
			t.Errorf("amountNumFormat(%d) = %q, want %q", minor, got, want)
		}
	}
	now := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	if got := statementFilename(7, "Acme & Sons!", now); got != "Acme___Sons_7_20260501_100000.xlsx" {
		t.Errorf("filename = %q", got)
	}
	if got := statementFilename(7, "!!!", now); got != "transacting_party_7_20260501_100000.xlsx" {
		t.Errorf("empty-slug filename = %q", got)
	}
}

func TestSanitizeXLSXString(t *testing.T) {
	if got := sanitizeXLSXString("a\x00b\x01c\td"); got != "abc\td" {
		t.Errorf("sanitize = %q", got)
	}
	if got := len([]rune(sanitizeXLSXString(strings.Repeat("x", excelMaxChars+10)))); got != excelMaxChars {
		t.Errorf("len = %d", got)
	}
}

func TestStatementWorkbookLayout(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Skipf("no tzdata: %v", err)
	}
	entries := []StatementEntry{
		entry("INV-1", 1, StatementInvoice, dec(t, "100.50")),
		entry("PAY-1", 2, StatementPayment, dec(t, "40.25")),
	}
	entries[0].Remarks = "first"
	data, err := writeStatementWorkbook(partyHeader{Name: "Acme", Kind: "Company", Email: "a@acme.test"}, entries, loc, time.Date(2026, 11, 5, 9, 41, 0, 0, time.UTC), 2)
	if err != nil {
		t.Fatalf("writeStatementWorkbook: %v", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = f.Close() }()
	if sheets := f.GetSheetList(); len(sheets) != 1 || sheets[0] != "Statement" {
		t.Fatalf("sheets = %v", sheets)
	}
	// Rows: 1 title, 2 Customer, 3 Kind, 4 Email, 5 Generated at, 6 blank, 7 headers, 8-9 entries, 10-12 totals.
	for cell, want := range map[string]string{
		"A1": "Statement", "A2": "Customer", "B2": "Acme", "A4": "Email", "B4": "a@acme.test",
		"A5": "Generated at", "B5": "05/11/2026 15:11:00",
		"A7": "Sr. No.", "B7": "Item Number", "C7": "Date", "D7": "Type", "E7": "Remarks", "F7": "Amount",
		"A8": "1", "B8": "INV-1", "C8": "01/05/26", "D8": "Invoice", "E8": "first", "F8": "100.50",
		"B9": "PAY-1", "D9": "Payment", "F9": "40.25",
		"A10": "Total Invoices", "F10": "100.50",
		"A11": "Total Payments", "F11": "40.25",
		"A12": "Net Balance", "F12": "60.25",
	} {
		got, err := f.GetCellValue("Statement", cell)
		if err != nil {
			t.Fatalf("GetCellValue(%s): %v", cell, err)
		}
		if cell == "C8" {
			// The date style is dd/mm/yyyy. Accept whichever rendering excelize chooses for it.
			if !strings.HasPrefix(got, "01/05/") {
				t.Errorf("%s = %q, want a 1 May date", cell, got)
			}
			continue
		}
		if got != want {
			t.Errorf("%s = %q, want %q", cell, got, want)
		}
	}
	if merged, _ := f.GetMergeCells("Statement"); len(merged) != 1 || merged[0].GetStartAxis() != "A1" || merged[0].GetEndAxis() != "F1" {
		t.Errorf("merge cells = %v", merged)
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	protected := false
	for _, zf := range zr.File {
		if zf.Name != "xl/worksheets/sheet1.xml" {
			continue
		}
		rc, _ := zf.Open()
		body, _ := io.ReadAll(rc)
		_ = rc.Close()
		protected = strings.Contains(string(body), "<sheetProtection")
	}
	if !protected {
		t.Error("sheet is not protected")
	}
}
